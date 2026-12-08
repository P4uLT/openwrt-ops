"""Bootstrap one disposable guest over its serial PTY, then print its host key."""

import os
import re
import select
import sys
import time
from pathlib import Path


def read_until(fd, pattern, seconds, trace=None):
    deadline = time.monotonic() + seconds
    data = b""
    while True:
        left = deadline - time.monotonic()
        if left <= 0 or not select.select([fd], [], [], left)[0]:
            if trace is not None:
                trace.write_bytes(data[-8192:])
            raise TimeoutError("serial response timed out")
        chunk = os.read(fd, 4096)
        if not chunk:
            raise RuntimeError("serial PTY closed")
        data += chunk
        if match := pattern.search(data):
            return match, data
        if len(data) >= 256 * 1024:
            raise RuntimeError("serial response exceeded 256 KiB")


def main(pty, nonce, trace, *steps):
    if not re.fullmatch(r"/dev/pts/\d+", pty) or not re.fullmatch(r"[0-9a-f]{16}", nonce):
        raise ValueError("invalid QEMU PTY or nonce")
    fd = os.open(pty, os.O_RDWR | os.O_NOCTTY | os.O_NONBLOCK)
    trace = Path(trace)
    phase = "boot prompt"
    try:
        prompt = re.compile(rb"(?m)^Please press Enter to activate this console\.\r?\n")
        read_until(fd, prompt, 60, trace)
        # askfirst reads buffered stdin before exec'ing ash. Send Enter
        # on its own, then wait for ash before sending the steps.
        phase = "shell prompt"
        shell = re.compile(rb"(?m)^root@[^:\r\n]+:[^\r\n]*# ")
        os.write(fd, b"\r\n")
        try:
            read_until(fd, shell, 4)
        except TimeoutError:
            os.write(fd, b"\r\n")
            read_until(fd, shell, 12, trace)
        keys = []
        for number, step in enumerate(steps, 1):
            phase = f"bootstrap step {number}"
            # Each step ends with a marker line carrying its exit code, so we can
            # tell when it finished and whether it passed.
            marker = f"LAB_{nonce}_{number}:"
            command = f"( set -e; {step.strip()} ); printf '\\n{marker}%s\\n' \"$?\"\r".encode()
            # BusyBox ash on this image truncates interactive lines at 510 bytes.
            if len(command) > 500 or b"\n" in command:
                raise RuntimeError("console bootstrap step must fit on one short shell line")
            if os.write(fd, command) != len(command):
                raise RuntimeError("short write to serial PTY")
            # An echo or a fragment at the end of a read is not completion.
            done = re.compile(rb"(?m)^" + marker.encode() + rb"(\d+)\r?\n")
            result, output = read_until(fd, done, 30, trace)
            if result[1] != b"0":
                trace.write_bytes(output[-8192:])
                raise RuntimeError(f"guest bootstrap returned {result[1].decode()}")
            keys += re.findall(rb"(?m)^(ssh-ed25519 [A-Za-z0-9+/=]+)(?: [^\r\n]*)?\r?\n", output[:result.start()])
        if len(keys) != 1:
            raise RuntimeError("guest did not print exactly one ed25519 host key")
        print(keys[0].decode("ascii"))
    except (OSError, RuntimeError) as error:
        raise SystemExit(f"QEMU console {phase}: {error}") from None
    finally:
        os.close(fd)


if __name__ == "__main__":
    main(*sys.argv[1:])
