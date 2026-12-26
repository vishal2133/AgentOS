"""Collect text-only provider deltas and reconstruct the normal validated reply."""
import json


class SpeechStream:
    def __init__(self, model, publish, hosted=False):
        self.model = model
        self.publish = publish
        self.hosted = hosted
        self.content = ""
        self.final = None
        self.usage = None

    def line(self, line):
        if not line or line.startswith(b":"):
            return
        if self.hosted:
            if not line.startswith(b"data:"):
                raise ValueError
            line = line[5:].strip()
            if line == b"[DONE]":
                return
        obj = json.loads(line)
        if obj["model"] != self.model:
            raise ValueError
        if self.hosted:
            self.usage = obj.get("usage") or (obj.get("x_groq") or {}).get("usage") or self.usage
            if not obj["choices"] and self.usage:
                return
            choice, = obj["choices"]
            msg = choice["delta"]
            done = choice.get("finish_reason")
        else:
            msg = obj["message"]
            done = obj["done"]
        if (self.final or msg.get("role", "assistant") != "assistant"
                or msg.get("tool_calls") or msg.get("function_call")):
            raise ValueError
        self.content += msg.get("content") or ""
        if len(self.content) > 8192:
            raise ValueError
        self.publish(self.content)
        if done:
            self.final = done if self.hosted else obj

    def finish(self):
        if not self.final:
            raise ValueError
        message = {"role": "assistant", "content": self.content}
        if self.hosted:
            return {"model": self.model, "usage": self.usage,
                    "choices": [{"finish_reason": self.final, "message": message}]}
        return dict(self.final, message=message)
