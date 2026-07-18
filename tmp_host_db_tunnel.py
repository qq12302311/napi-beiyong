import os
import socket
import threading
import time

import paramiko


LOCAL_HOST = os.getenv("LOCAL_HOST", "127.0.0.1")
LOCAL_PORT = int(os.getenv("LOCAL_PORT", "13306"))
REMOTE_HOST = os.getenv("REMOTE_HOST", "172.18.0.3")
REMOTE_PORT = int(os.getenv("REMOTE_PORT", "3306"))
SSH_HOST = os.getenv("SSH_HOST", "43.161.252.34")
SSH_USER = os.getenv("SSH_USER", "root")
SSH_PASS = os.getenv("SSH_PASS", "^*##kjgriuh@HGFiu-4235")

client = None
transport = None
transport_lock = threading.Lock()


def close_ssh():
    global client, transport
    if client is not None:
        try:
            client.close()
        except Exception:
            pass
    client = None
    transport = None


def ensure_transport():
    global client, transport
    with transport_lock:
        if transport is not None and transport.is_active():
            return transport

        close_ssh()
        print("host db tunnel connecting...", flush=True)
        next_client = paramiko.SSHClient()
        next_client.set_missing_host_key_policy(paramiko.AutoAddPolicy())
        next_client.connect(
            SSH_HOST,
            username=SSH_USER,
            password=SSH_PASS,
            timeout=20,
            banner_timeout=20,
            auth_timeout=20,
        )
        next_transport = next_client.get_transport()
        if next_transport is None or not next_transport.is_active():
            next_client.close()
            raise RuntimeError("ssh transport inactive after connect")
        next_transport.set_keepalive(20)
        client = next_client
        transport = next_transport
        print("host db tunnel connected", flush=True)
        return transport


def close_socket(sock):
    if sock is None:
        return
    try:
        sock.shutdown(socket.SHUT_RDWR)
    except Exception:
        pass
    try:
        sock.close()
    except Exception:
        pass


def pipe(src, dst):
    try:
        while True:
            data = src.recv(65536)
            if not data:
                break
            dst.sendall(data)
    except Exception:
        pass
    finally:
        close_socket(src)
        close_socket(dst)


def handle(conn, addr):
    chan = None
    try:
        trans = ensure_transport()
        chan = trans.open_channel(
            "direct-tcpip",
            (REMOTE_HOST, REMOTE_PORT),
            addr,
            timeout=20,
        )
        threading.Thread(target=pipe, args=(conn, chan), daemon=True).start()
        threading.Thread(target=pipe, args=(chan, conn), daemon=True).start()
    except Exception as exc:
        print(f"host db tunnel connection error from {addr}: {exc}", flush=True)
        if "SSH session not active" in str(exc) or "inactive" in str(exc).lower():
            close_ssh()
        close_socket(conn)
        close_socket(chan)


server = socket.socket(socket.AF_INET, socket.SOCK_STREAM)
server.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
server.bind((LOCAL_HOST, LOCAL_PORT))
server.listen(200)
print(f"host db tunnel listening on {LOCAL_HOST}:{LOCAL_PORT}", flush=True)

while True:
    try:
        conn, addr = server.accept()
        threading.Thread(target=handle, args=(conn, addr), daemon=True).start()
    except Exception as exc:
        print(f"host db tunnel accept error: {exc}", flush=True)
        time.sleep(1)
