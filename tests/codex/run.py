"""Exercise the production CLI through two isolated coding clients."""

import argparse
import json
import os
import secrets
import select
import shutil
import subprocess
import time
from contextlib import ExitStack
from pathlib import Path


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def wait_for(action, label, seconds=30):
    deadline = time.monotonic() + seconds
    while time.monotonic() < deadline:
        if action():
            return
        time.sleep(0.4)
    raise TimeoutError(label)


class Peer:
    def __init__(self, stack, network, name, project, client):
        key = client.upper() + "_BIN"
        executable = os.environ.get(key) or shutil.which(client)
        check(executable, f"Install {client} or set {key} to its native executable")
        binary = Path(executable).resolve(strict=True)
        cli = Path(os.environ.get("LANA2A_BIN", "bin/lana2a")).resolve(strict=True)
        script = Path(__file__).resolve().with_name("peer.py")
        container = network + "-" + name
        self.name = name
        self.pipe = subprocess.Popen(
            [
                "docker",
                "run",
                "--rm",
                "-i",
                "--network",
                network,
                "--name",
                container,
                "--security-opt",
                "no-new-privileges",
                "--cap-drop",
                "ALL",
                "-v",
                f"{binary}:/usr/bin/{client}:ro",
                "-v",
                f"{cli}:/usr/bin/lana2a:ro",
                "-v",
                f"{script}:/peer.py:ro",
                "-v",
                f"{script.with_name('claude_client.py')}:/claude_client.py:ro",
                "lana-codex-lab",
                "dbus-run-session",
                "--",
                "python3",
                "-u",
                "/peer.py",
                name,
                project,
                client,
            ],
            text=True,
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
        )
        stack.callback(self.cleanup, container)
        check(self.read() == "ready", "Peer startup failed")

    def cleanup(self, container):
        self.pipe.stdin.close()
        try:
            self.pipe.wait(timeout=6)
        except subprocess.TimeoutExpired:
            subprocess.run(["docker", "stop", "-t", "2", container], check=False)
            self.pipe.wait(timeout=10)

    def read(self):
        check(select.select([self.pipe.stdout], [], [], 42)[0], self.name + " timed out")
        response = self.pipe.stdout.readline()
        check(response, self.name + " exited")
        return json.loads(response)

    def __call__(self, op, *args, **kwargs):
        self.pipe.stdin.write(json.dumps([op, args, kwargs]) + "\n")
        self.pipe.stdin.flush()
        return self.read()

    def notice(self):
        wait_for(lambda: self("notice"), self.name + " missing incoming item")

    def inbox(self, preview, decision="yes"):
        self.notice()
        return self("tool", "inbox", decision=decision, preview=preview)


def exercise(alice, bob):
    check(alice("tool", "peers")["Project"] == "web", "Wrong project")
    print("PASS independent MCP sessions")
    wait_for(lambda: "bob" in alice("tool", "peers")["NearbyUnverified"], "LAN discovery")
    invite = bob("cli", "invite")
    fingerprint = alice("cli", "status").split("Fingerprint ")[1].splitlines()[0]
    alice("cli", "pair", "bob", stdin=invite + "\n")
    check(bob.inbox(fingerprint)["Kind"] == "paired", "Pairing failed")
    wait_for(lambda: "@bob/api" in alice("tool", "peers")["Online"], "Pairing acknowledgement")
    print("PASS discovery, fingerprint review and mutual pairing")

    question = "What is the synthetic checkout status?"
    ask = {"target": "@bob/api", "text": question}
    alice("tool", "ask", ask, "no", question, error=True)
    check("ask queued" not in alice("cli", "status"), "Declined question queued")
    sent = alice("tool", "ask", ask, "yes", question)
    item = bob.inbox(question)
    check(item["Text"] == question and item["ID"] == sent["QueuedID"], "Wrong question")
    answer = {"id": item["ID"], "text": "HTTP 410"}
    bob("tool", "reply", answer, "no", answer["text"], error=True)
    answer["text"] = "HTTP 410 Gone"
    bob("tool", "reply", answer, "yes", answer["text"])
    reply = alice.inbox(answer["text"])
    check(reply["Text"] == answer["text"] and reply["ID"] == item["ID"], "Wrong answer")
    print("PASS send denial, question review, draft rejection, approved reply and correlation")

    item = alice("tool", "ask", ask, "yes", question)
    denied = bob.inbox(question, "no")
    check(denied["Kind"] == "declined" and not denied["Text"], "Denied text was returned")
    declined = alice.inbox("Declined")
    check(declined["Kind"] == "decline" and declined["ID"] == item["QueuedID"], "Wrong decline")
    check(bob("tool", "inbox")["Kind"] == "empty", "Duplicate question")
    print("PASS recipient refusal, decline routing and no duplicate delivery")


def attachments(alice, bob):
    alice("stage")
    bob("cli", "policy", "alice", "api", "auto")
    ask = {"target": "@bob/api", "text": "Review the file", "file": "sample.txt"}
    alice("tool", "ask", ask, "yes", "Attachment sample.txt")
    bob.notice()
    check(not bob("downloaded"), "Saved before review")
    item = bob("tool", "inbox", decision="yes", preview="Attachment sample.txt")
    check(item["SavedFile"] and bob("downloaded"), "Unexpected file content or filename")
    bob("cli", "policy", "alice", "api", "manual")
    print("PASS file approval under automatic policy, payload and download suffix")


def restart_and_revoke(alice, bob):
    bob("stop")
    text = "Offline delivery for the lab"
    ask = {"target": "@bob/api", "text": text}
    receipt = alice("tool", "ask", ask, "yes", text)
    time.sleep(3)
    check("ask queued" in alice("cli", "status"), "Lost offline message")
    check(alice("sealed", text), "Offline message stored in cleartext or public vault")
    alice("stop")
    alice("start")
    bob("start")
    received = bob.inbox(text)
    check(received["ID"] == receipt["QueuedID"] and received["Text"] == text, "Wrong offline delivery")
    check(bob("tool", "inbox")["Kind"] == "empty", "Replayed after restart")
    print("PASS two restarts, encrypted queue and one offline delivery")

    alice("cli", "ttl", "1m")
    ask["target"] = "@bob/unavailable"
    alice("tool", "ask", ask, "yes", text)
    check("ask queued" in alice("cli", "status"), "Missing directed queue item")
    check(bob("tool", "inbox")["Kind"] == "empty", "Wrong project received a message")
    wait_for(lambda: "ask queued" not in alice("cli", "status"), "Message expiry", 75)
    print("PASS expiry of undelivered item after the one-minute TTL")
    alice("tool", "ask", ask, "yes", text)
    check("ask queued" in alice("cli", "status"), "Expected a queued item before revocation")
    alice("cli", "forget", "bob")
    check("ask queued" not in alice("cli", "status"), "Queue remained after revocation")
    alice("tool", "ask", ask, error=True)
    check(not alice("tool", "peers")["Paired"], "Trust remained after revocation")
    print("PASS directed routing, revocation, queue cleanup and refusal after removal")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--clients", nargs=2, choices=("codex", "claude"), default=("codex", "codex"))
    sender, recipient = parser.parse_args().clients
    print(f"Testing {sender} to {recipient} and back")
    network = "lana2a-lab-" + secrets.token_hex(5)
    with ExitStack() as stack:
        subprocess.run(
            [
                "docker",
                "network",
                "create",
                "--opt",
                "com.docker.network.bridge.inhibit_ipv4=true",
                "--opt",
                "com.docker.network.bridge.enable_ip_masquerade=false",
                network,
            ],
            check=True,
            stdout=subprocess.DEVNULL,
        )
        stack.callback(
            subprocess.run, ["docker", "network", "rm", network], check=True, stdout=subprocess.DEVNULL
        )
        alice = Peer(stack, network, "alice", "web", sender)
        bob = Peer(stack, network, "bob", "api", recipient)
        exercise(alice, bob)
        attachments(alice, bob)
        restart_and_revoke(alice, bob)


if __name__ == "__main__":
    main()
