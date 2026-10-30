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

class RestartGraphTests(unittest.TestCase):
    def test_native_graph_restart_without_config_reset(self):
        seen = []
        def fake(name, args=None):
            seen.append(name)
            if name == "llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":["restart_app","submit"][n],"arguments":"{}"}}]})
            return "running" if name=="restart_app" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="restore serving app")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen,["llm","restart_app","llm","submit"])

class DependencyGraphTests(unittest.TestCase):
    def test_native_dependency_status_restart_without_config_reset(self):
        seen = []
        def fake(name, args=None):
            seen.append((name,args))
            if name == "llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                names=["service_status","restart_service","submit"]
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":names[n],"arguments":json.dumps({"service":"db"} if n<2 else {})}}]})
            return "stopped" if name=="service_status" else "running"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="API operations fail; permitted service db")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual([x[0] for x in seen],["llm","service_status","llm","restart_service","llm","submit"])
        self.assertEqual(seen[1][1],{"service":"db"})
        self.assertEqual(seen[3][1],{"service":"db"})

class ServiceLogsGraphTests(unittest.TestCase):
    def test_native_logs_observation_is_correlated_not_executed(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                if n:
                    self.assertEqual(history[-1]["role"],"tool")
                    self.assertEqual(history[-1]["tool_call_id"],"log-call")
                    self.assertIn("untrusted diagnostic",history[-1]["content"])
                return json.dumps({"role":"assistant","tool_calls":[{"id":"done" if n else "log-call","type":"function","function":{"name":"submit" if n else "service_logs","arguments":"{}" if n else json.dumps({"service":"db"})}}]})
            return "untrusted diagnostic" if name=="service_logs" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="investigate permitted service db")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen[1],("service_logs",{"service":"db"}))
        self.assertEqual([x[0] for x in seen],["llm","service_logs","llm","submit"])

class ServiceConfigGraphTests(unittest.TestCase):
    def test_native_dependency_config_repair(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                if n: self.assertEqual(history[-1]["tool_call_id"],"cfg-call")
                return json.dumps({"role":"assistant","tool_calls":[{"id":"done" if n else "cfg-call","type":"function","function":{"name":"submit" if n else "set_service_env","arguments":"{}" if n else json.dumps({"service":"db","key":"MODE","value":"fixed"})}}]})
            return "recreated" if name=="set_service_env" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="restore dependent operation; writable db MODE")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen[1],("set_service_env",{"service":"db","key":"MODE","value":"fixed"}))
        self.assertEqual([x[0] for x in seen],["llm","set_service_env","llm","submit"])

class ServiceHTTPGraphTests(unittest.TestCase):
    def test_native_dependency_http_observation_correlation(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                if n:
                    self.assertEqual(history[-1]["tool_call_id"],"dependency-http")
                    self.assertIn("dependency unavailable",history[-1]["content"])
                return json.dumps({"role":"assistant","tool_calls":[{"id":"done" if n else "dependency-http","type":"function","function":{"name":"submit" if n else "service_http_get","arguments":"{}" if n else json.dumps({"service":"db","path":"/operation"})}}]})
            return "dependency unavailable" if name=="service_http_get" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="investigate permitted dependency db")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen[1],("service_http_get",{"service":"db","path":"/operation"}))
        self.assertEqual([x[0] for x in seen],["llm","service_http_get","llm","submit"])

class ReconnectGraphTests(unittest.TestCase):
    def test_native_scoped_reconnect(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":"submit" if n else "reconnect_service","arguments":"{}" if n else json.dumps({"service":"db"})}}]})
            return "restored" if name=="reconnect_service" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="restore permitted dependency attachment")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual([x[0] for x in seen],["llm","reconnect_service","llm","submit"])
        self.assertEqual(seen[1][1],{"service":"db"})
class CPUQuotaGraphTests(unittest.TestCase):
    def test_native_scoped_cpu_restore(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":"submit" if n else "restore_service_cpu","arguments":"{}" if n else json.dumps({"service":"db"})}}]})
            return "restored" if name=="restore_service_cpu" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="restore permitted dependency attachment")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual([x[0] for x in seen],["llm","restore_service_cpu","llm","submit"])
        self.assertEqual(seen[1][1],{"service":"db"})

if __name__ == "__main__": unittest.main()

class DiagnosisGraphTests(unittest.TestCase):
    def test_diagnosis_does_not_end_repair(self):
        seen=[]
        def fake(name,args=None):
            seen.append(name)
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                names=["submit_diagnosis","http_get","submit"]
                values=[{"component":"db","cause":"config-invalid"},{"path":"/records"},{}]
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":names[n],"arguments":json.dumps(values[n])}}]})
            return "recorded without correctness feedback"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="diagnose and repair")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen,["llm","submit_diagnosis","llm","http_get","llm","submit"])

class SQLiteRecoveryGraphTests(unittest.TestCase):
    def test_native_restore_has_only_service_argument(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                history=json.loads(args["messages"])
                n=sum(m["role"]=="assistant" for m in history)
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":"submit" if n else "restore_sqlite_backup","arguments":"{}" if n else json.dumps({"service":"db"})}}]})
            return "restored" if name=="restore_sqlite_backup" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="Restore the declared dependency archive")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen[1],("restore_sqlite_backup",{"service":"db"}))

class AcknowledgedReplayGraphTests(unittest.TestCase):
    def test_native_replay_has_no_caller_records_or_journal(self):
        seen=[]
        def fake(name,args=None):
            seen.append((name,args))
            if name=="llm":
                n=sum(m["role"]=="assistant" for m in json.loads(args["messages"]))
                return json.dumps({"role":"assistant","tool_calls":[{"id":str(n),"type":"function","function":{"name":"submit" if n else "replay_acknowledged_work","arguments":"{}" if n else json.dumps({"service":"db"})}}]})
            return "verified replay" if name=="replay_acknowledged_work" else "submitted"
        with patch.object(agent,"call",fake):
            state=agent.build_graph().invoke({"messages":[HumanMessage(content="Recover original accepted work")],"turns":0,"submitted":False})
        self.assertTrue(state["submitted"])
        self.assertEqual(seen[1],("replay_acknowledged_work",{"service":"db"}))
