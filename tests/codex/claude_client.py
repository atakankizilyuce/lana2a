"""Exercise real Claude Code tool calls through a loopback Messages API fixture."""

import json
import os
import secrets
import subprocess
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TOOLS = {"mcp__lana2a__" + name for name in ("peers", "ask", "inbox", "reply")}


class Messages(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass

    def event(self, kind, **data):
        payload = json.dumps({"type": kind, **data})
        self.wfile.write(f"event: {kind}\ndata: {payload}\n\n".encode())

    def do_POST(self):
        request = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if not self.path.startswith("/v1/messages") or not request.get("messages"):
            self.send_error(404)
            return
        tools = {t.get("name") for t in request.get("tools", [])}
        if not TOOLS.issubset(tools):
            self.send_error(400, "Missing LANA2A tools")
            return
        # Request one predetermined tool, then end the turn on its actual result.
        # Never let text received from a peer select a tool or its arguments.
        content = request["messages"][-1]["content"]
        results = [x for x in content if x["type"] == "tool_result"] if isinstance(content, list) else []
        if results:
            self.server.result = results[0]
            block = {"type": "text", "text": ""}
            delta = {"type": "text_delta", "text": "Done"}
        else:
            name, args = self.server.tool
            block = {"type": "tool_use", "id": "toolu_" + secrets.token_hex(8), "name": name, "input": {}}
            delta = {"type": "input_json_delta", "partial_json": json.dumps(args)}
        usage = {"input_tokens": 25, "output_tokens": 1}
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.end_headers()
        self.event("message_start", message={
            "type": "message", "id": "msg_" + secrets.token_hex(8), "model": request["model"],
            "role": "assistant", "content": [], "stop_reason": None, "stop_sequence": None, "usage": usage,
        })
        self.event("content_block_start", index=0, content_block=block)
        self.event("content_block_delta", index=0, delta=delta)
        self.event("content_block_stop", index=0)
        reason = "end_turn" if results else "tool_use"
        self.event("message_delta", delta={"stop_reason": reason, "stop_sequence": None}, usage=usage)
        self.event("message_stop")


class ClaudeSession:
    def __init__(self, cli, name, project):
        self.cli = cli
        self.provider = ThreadingHTTPServer(("127.0.0.1", 0), Messages)
        threading.Thread(target=self.provider.serve_forever, daemon=True).start()
        os.environ.update(
            ANTHROPIC_BASE_URL=f"http://127.0.0.1:{self.provider.server_port}",
            ANTHROPIC_API_KEY="offline-test-placeholder",
            CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC="1",
            DISABLE_AUTOUPDATER="1",
            ENABLE_TOOL_SEARCH="false",
        )
        for _ in range(2):
            cli("setup", "claude", "--name", name, "--interface", "eth0")
        cli("project", project)
        self.start()

    def start(self):
        self.process = subprocess.Popen(
            [
                "claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json",
                "--verbose", "--permission-prompt-tool", "stdio", "--allowedTools", ",".join(sorted(TOOLS)),
            ],
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True,
        )
        self.tool("peers")

    def stop(self):
        self.process.stdin.close()
        self.process.wait(timeout=12)

    def notice(self):
        # Manual inbox mode. Authenticated channel wakes require a separate live test.
        for line in self.cli("status").splitlines():
            fields = line.split()
            if len(fields) == 4 and fields[2] == "pending":
                return True
        return False

    def send(self, data):
        self.process.stdin.write(json.dumps(data) + "\n")
        self.process.stdin.flush()

    def tool(self, name, arguments=None, decision=None, preview=None, error=False):
        tool = "mcp__lana2a__" + name
        if tool not in TOOLS:
            raise ValueError("Unknown tool")
        self.provider.tool = (tool, arguments or {})
        self.provider.result = None
        reviewed = False
        self.send({"type": "user", "message": {"role": "user", "content": "Run the next local test."}})
        for line in self.process.stdout:
            event = json.loads(line)
            if event["type"] == "control_request":
                form = event["request"]
                if (reviewed or not decision or not preview or form["subtype"] != "elicitation"
                        or form["mcp_server_name"] != "lana2a" or preview not in form["message"]):
                    raise RuntimeError("Unexpected approval request or preview")
                reviewed = True
                answer = {"action": "accept", "content": {"decision": decision}}
                self.send({"type": "control_response", "response": {
                    "subtype": "success", "request_id": event["request_id"], "response": answer,
                }})
            if event["type"] == "result":
                result = self.provider.result
                if event["subtype"] != "success" or not result or bool(result.get("is_error")) != error:
                    raise RuntimeError(f"Unexpected Claude Code result for {name}")
                if bool(decision) != reviewed:
                    raise RuntimeError("Expected an interactive approval form")
                return {} if error else json.loads(result["content"])
        raise RuntimeError("Claude Code exited before the tool completed")
