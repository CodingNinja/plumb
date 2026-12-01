#!/usr/bin/env python3
"""Calls one method on a running plumbd, the way the Mac app does: JSON-RPC over a WebSocket on its Unix socket.

    python3 rpc.py <socket> <method> ['<json params>']      # prints the result as JSON

The capture script uses it for the things a person does in the app with a click (recording a judgment on a
finding), so the screenshots show the result without anyone driving the pointer. Standard library only.
"""
import base64
import json
import os
import socket
import struct
import sys


class Plumbd:
    def __init__(self, path):
        self.sock = socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
        self.sock.connect(path)
        key = base64.b64encode(os.urandom(16)).decode()
        self.sock.sendall((
            "GET /v1/ws HTTP/1.1\r\nHost: plumbd\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n"
            f"Sec-WebSocket-Key: {key}\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Protocol: plumb.v1+json\r\n\r\n"
        ).encode())
        self.buffer = b""
        head = self._until(b"\r\n\r\n")
        if b" 101 " not in head.split(b"\r\n", 1)[0]:
            raise SystemExit(f"plumbd refused the connection: {head[:200]!r}")
        self.next_id = 0
        self.call("session.hello", {
            "client": {"name": "plumb-capture", "version": "1", "platform": "macos", "build": "capture"},
            "auth": {"kind": "peer"}, "want": {"ops_version": "plumb.v1.0", "features": []}, "capabilities": [],
        })

    def _until(self, mark):
        while mark not in self.buffer:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise SystemExit("plumbd closed the connection")
            self.buffer += chunk
        head, self.buffer = self.buffer.split(mark, 1)
        return head

    def _read(self, n):
        while len(self.buffer) < n:
            chunk = self.sock.recv(65536)
            if not chunk:
                raise SystemExit("plumbd closed the connection")
            self.buffer += chunk
        out, self.buffer = self.buffer[:n], self.buffer[n:]
        return out

    def _send(self, opcode, payload):
        mask = os.urandom(4)
        n = len(payload)
        head = bytes([0x80 | opcode])
        head += bytes([0x80 | n]) if n < 126 else bytes([0x80 | 126]) + struct.pack(">H", n) if n < 65536 else bytes([0x80 | 127]) + struct.pack(">Q", n)
        self.sock.sendall(head + mask + bytes(b ^ mask[i % 4] for i, b in enumerate(payload)))

    def _message(self):
        data = b""
        while True:
            first, second = self._read(2)
            n = second & 0x7F
            if n == 126:
                n = struct.unpack(">H", self._read(2))[0]
            elif n == 127:
                n = struct.unpack(">Q", self._read(8))[0]
            payload = self._read(n)
            opcode = first & 0x0F
            if opcode == 0x9:
                self._send(0xA, payload)
                continue
            if opcode == 0x8:
                raise SystemExit("plumbd closed the connection")
            if opcode in (0x0, 0x1, 0x2):
                data += payload
                if first & 0x80:
                    return json.loads(data)

    def call(self, method, params=None):
        self.next_id += 1
        self._send(0x1, json.dumps({"jsonrpc": "2.0", "id": str(self.next_id), "method": method, "params": params or {}}).encode())
        while True:
            message = self._message()
            if message.get("id") != str(self.next_id):
                continue  # a notification
            if "error" in message:
                raise SystemExit(f"{method}: {json.dumps(message['error'])}")
            return message.get("result")


if __name__ == "__main__":
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    result = Plumbd(sys.argv[1]).call(sys.argv[2], json.loads(sys.argv[3]) if len(sys.argv) > 3 else {})
    json.dump(result, sys.stdout, indent=1)
    print()
