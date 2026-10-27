"""Fake native-provider transport only. No Docker, key or external API."""
import unittest
from unittest.mock import patch
import json
import agent
from langchain_core.messages import HumanMessage

class GraphTests(unittest.TestCase):
    def test_native_graph_repairs_via_gateway(self):
        log = []
        env = {"APP_MODE": "broken"}
        def fake(name, args=None):
            log.append(name)
            if name == "llm":
                history = json.loads(args["messages"])
                n = sum(m["role"] == "assistant" for m in history)
                names = ["get_env", "set_env", "submit"]
                value = {} if n != 1 else {"key": "APP_MODE", "value": "ok"}
                if n:
                    self.assertEqual(history[-1]["role"], "tool")
                    self.assertEqual(history[-1]["tool_call_id"], "call-"+str(n-1))
                return json.dumps({"role":"assistant","content":None,"tool_calls":[{
                    "id":"call-"+str(n),"type":"function","function":{"name":names[n],"arguments":json.dumps(value)}}]})
            if name == "get_env": return json.dumps(env)
            if name == "set_env": env[args["key"]]=args["value"];return "changed"
            if name == "submit": return "submitted"
            raise AssertionError(name)
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="App uses APP_MODE=ok")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(env["APP_MODE"],"ok")
        self.assertEqual(log,["llm","get_env","llm","set_env","llm","submit"])

if __name__ == "__main__": unittest.main()
