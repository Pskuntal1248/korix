#!/bin/bash
# Korix approved paid run: ONE model-repair attempt (GPT-4o mini via OpenRouter,
# <=10 calls, 4096 tokens/call, cap $0.05) + ONE read-only disk helper.
# No Mockaroo, no retries, no push. The attempt burns on ANY failure.
# If the run outcome becomes UNKNOWN, the server is LEFT RUNNING for follow-up;
# it is never killed while a run's state is unknown.
set -u
export OUT=/var/folders/22/kl195v356yjgc_jytp1gt98h0000gn/T/korix-fix.j48EU8
export TOKEN_FILE="$OUT/serve-token-$(date +%Y%m%d%H%M%S).txt"
SERVE_PID=""
LEAVE_RUNNING=0
cleanup() { [ "$LEAVE_RUNNING" = 0 ] && [ -n "$SERVE_PID" ] && kill "$SERVE_PID" 2>/dev/null; }
trap cleanup EXIT
stop() { echo "STOP: $1"; exit 1; }

cd /Users/testuser/korix || stop "repo missing"
[ "$(git branch --show-current)" = main ] && [ -z "$(git status --porcelain)" ] || stop "not clean main"
git merge-base --is-ancestor 5424841b1d7893219ee67975c20033d9748f0089 HEAD || stop "checkpoint 5424841 not an ancestor of HEAD"
git diff --quiet 5424841b1d7893219ee67975c20033d9748f0089 HEAD -- . ':(exclude)scripts/korix-paid-run.sh' ':(exclude)cmd/korix/paidrun_onboarding_test.go' || stop "source changed since checkpoint 5424841"
[ -x "$OUT/korix" ] && [ -f "$OUT/runtime-policy.json" ] && [ -f "$OUT/scenario.yaml" ] && [ -f "$OUT/measured-profile.json" ] || stop "artifacts missing"
[ "$(shasum -a 256 "$OUT/experiment.yaml" | awk '{print $1}')" = d86e67c7e7d175e870b0eb9e648c0728eb72a9e15066ee85a91c58e106ebaf1e ] || stop "profile hash"
[ -n "${OPENROUTER_API_KEY:-}" ] || stop "OPENROUTER_API_KEY not set in this shell - report this; do not paste the key anywhere"
[ ! -e "$TOKEN_FILE" ] || stop "token file exists"
[ ! -e "$OUT/korix-history" ] || stop "history dir exists; first attempt expected - report, do not retry"
python3 -c "import socket,sys; sys.exit(0 if socket.socket().connect_ex(('127.0.0.1',8123))!=0 else 1)" || stop "port 8123 already in use"
echo "ANCHOR OK"

cat > "$OUT/runprep.py" <<'PYEOF'
import json,os,datetime,hashlib,urllib.request
out=os.environ["OUT"]
def stop(m): print("STOP: "+m); raise SystemExit(1)
pol=json.load(open(out+"/runtime-policy.json"))
exp={"per_service_max":{"memory_mib":1024,"cpu":2.0,"pids":512,"tmpfs_mib":128},"application_total_max":{"memory_mib":2048,"cpu":4.0,"pids":1024,"tmpfs_mib":128},"default_service":{"memory_mib":512,"cpu":1.0,"pids":256,"tmpfs_mib":64},"trusted_local_build":False,"scored_admission":{"measured_profile":"measured-profile.json","headroom":2.0,"exclusive_experiment":True,"max_profile_age_hours":24,"capacity_evidence":"disk-observation-2.json"}}
if pol!=exp: stop("runtime-policy.json differs from the approved values")
prof=json.load(open(out+"/measured-profile.json"))
if (prof.get("agent_working_set_mib"),prof.get("image_mib"),prof.get("build_peak_mib"))!=(512,1024,1024): stop("promoted profile caps differ from approved 512/1024/1024")
peaks=[s.get("peak_working_set_mib") for s in prof.get("services",[])]
if not peaks or sum(peaks)!=57: stop("promoted profile service peaks differ from the approved measured 57MiB")
if (prof.get("app_sha256"),prof.get("workload_sha256"),prof.get("inputs_sha256"))!=("14a358b9240e705e1306178adc6dd5e439504187db234def08a743892cf33c85","6cabc41f5422da16065c6d0d854a1ac6615ee3d51f943203c59ac8ac83cfd9f1","b6ae075305cfc8b4ed469272bfe0cc2ac061a96aade48998d3a474ba292d8b01"): stop("promoted profile digests differ")
h=hashlib.sha256(open(out+"/scenario.yaml","rb").read()).hexdigest()
if h!="c03435cf6210155ce460dd5548c68f5ede2520449d7278d64b08a6f2bc41fe3d": stop("scenario.yaml differs from the admitted bytes")
print("BINDINGS OK policy+caps+peak+digests+scenario")
try:
    r=urllib.request.urlopen(urllib.request.Request("https://openrouter.ai/api/v1/key",headers={"Authorization":"Bearer "+os.environ["OPENROUTER_API_KEY"]}),timeout=10)
    d=json.load(r)["data"]; lim,rem=d.get("limit"),d.get("limit_remaining")
    ok=bool(lim and rem and lim>0 and 0<rem<=0.05 and rem<=lim and d.get("limit_reset") is None)
except Exception:
    stop("key preflight unavailable (network/provider); nothing spent")
if not ok: stop("key needs a non-resetting lifetime limit with <= $0.05 remaining")
print("KEY PREFLIGHT PASS")
exp2=(datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(hours=2)).strftime("%Y-%m-%dT%H:%M:%SZ")
g={"id":"flaskr-repair-01","project_id":"p-flaskr","profile_sha256":"d86e67c7e7d175e870b0eb9e648c0728eb72a9e15066ee85a91c58e106ebaf1e","expires_at":exp2,"env_file":out+"/no-key-file","model":"openai/gpt-4o-mini","provider":"openai","max_calls":10,"max_tokens":4096,"input_usd_per_million":0.15,"output_usd_per_million":0.6,"max_run_usd":0.05}
c={"projects":[{"id":"p-flaskr","name":"flaskr","project":"/Users/testuser/korix/test/flaskr-model","runtime_policy":out+"/runtime-policy.json","model_approval":g}]}
json.dump(c,open(out+"/serve-config.json","w"))
print("config written, grant expires",exp2)
PYEOF
python3 "$OUT/runprep.py" || stop "preparation"

rm -f "$OUT/disk-observation-2.json"
"$OUT/korix" capacity-probe --confirm-readonly-helper --local-image-id sha256:5789aa194f757888f41fa3d48e14b6feaa1b57c0af0b56fcb1372d6474d3bff0 --out "$OUT/disk-observation-2.json" || stop "helper"
[ "$(docker ps -a --format '{{.Names}}' | grep -c '^korix-capacity-' || true)" = "0" ] || stop "helper leftovers present"

cat > "$OUT/runclient.py" <<'PYEOF'
import json,os,time,urllib.request,urllib.error
out=os.environ["OUT"]; base="http://127.0.0.1:8123"; tf=os.environ["TOKEN_FILE"]
ACTIVE={"accepted","running","cancelling"}
TERMINAL={"passed","failed","unscored","cancelled","interrupted"}
def tok():
    try: return open(tf).read().strip()
    except Exception: return ""
def req(method,path,body=None,idk=None):
    h={"Authorization":"Bearer "+tok(),"Content-Type":"application/json"}
    if idk: h["Idempotency-Key"]=idk
    r=urllib.request.Request(base+path,method=method,data=json.dumps(body).encode() if body else None,headers=h)
    try:
        with urllib.request.urlopen(r,timeout=15) as res: return res.status,json.load(res)
    except urllib.error.HTTPError as e:
        try: return e.code,json.load(e)
        except Exception: return e.code,{}
    except Exception: return 0,{}
ready=False
for _ in range(15):
    time.sleep(1)
    if tok() and req("GET","/v1/experiments")[0]==200: ready=True; break
if not ready: print("STOP: server not ready (no run submitted)"); raise SystemExit(1)
profile=open(out+"/experiment.yaml").read()
st,reg=req("POST","/v1/onboarding",{"project_id":"p-flaskr","profile_yaml":profile},"flaskr-repair-01-onboard")
if st==0:
    print("UNKNOWN: onboarding transport failed; registration MAY have completed - it is idempotent, but this script does not retry; server LEFT RUNNING; do not rerun this script")
    raise SystemExit(2)
if st!=201:
    print("STOP: onboarding rejected",st,str(reg.get("code",""))[:80],str(reg.get("message",""))[:160]); raise SystemExit(1)
exp=(reg.get("experiment") or {}).get("id")
if not isinstance(exp,str) or not exp.startswith("owned-"):
    print("STOP: onboarding returned no owned experiment id"); raise SystemExit(1)
print("registered owned experiment:",exp)
st,rec=req("POST","/v1/runs",{"experiment_id":exp},"flaskr-repair-01-a")
rid=rec.get("run_id") if isinstance(rec,dict) else None
if st==0:
    print("UNKNOWN: run submission transport failed; the run MAY have been accepted - idempotency key flaskr-repair-01-a prevents a duplicate")
    print("recovery: inspect "+out+"/korix-history/run-*/run.json, or GET /v1/runs with the token file; server LEFT RUNNING; do not rerun this script")
    raise SystemExit(2)
if st not in (200,201,202) or not rid:
    print("STOP: run not accepted",st,str(rec.get("code",""))[:80],str(rec.get("message",""))[:120]); raise SystemExit(1)
print("run accepted:",rid)
open(out+"/.run_id","w").write(rid)
def show(r):
    print("record: state=%s cleanup=%s cancel_requested=%s missing_evidence=%s"%(r.get("state"),r.get("cleanup"),r.get("cancel_requested"),r.get("missing_evidence")))
last=None; unknown=0; final=None
for _ in range(48):
    st2,r2=req("GET","/v1/runs/"+rid)
    s=r2.get("state") if st2==200 and isinstance(r2,dict) else None
    if s in TERMINAL: show(r2); final=s; break
    if s in ACTIVE:
        if s!=last: print("state:",s); last=s
        unknown=0
    else:
        unknown+=1
        if unknown>=3:
            print("UNKNOWN: run state unreadable 3 consecutive polls (last HTTP %s, raw state %r)"%(st2,s))
            print("server LEFT RUNNING; recovery: GET /v1/runs/"+rid+" with the token file, or read "+out+"/korix-history/"+rid+"/run.json; do not rerun this script")
            raise SystemExit(2)
    time.sleep(15)
if not final:
    print("poll timeout; requesting cancel")
    sc,rc2=req("POST","/v1/runs/"+rid+"/cancel")
    print("cancel response:",sc,str((rc2 or {}).get("state",(rc2 or {}).get("code","")))[:40])
    for _ in range(8):
        time.sleep(15)
        st3,r3=req("GET","/v1/runs/"+rid)
        s=r3.get("state") if st3==200 and isinstance(r3,dict) else None
        if s in TERMINAL: show(r3); final=s; break
        if s in ACTIVE and s!=last: print("state:",s); last=s
if not final:
    print("UNKNOWN: no terminal state after cancel; server gets SIGTERM (source-verified graceful: cancels active run, waits up to 90s); final record read from history next")
    raise SystemExit(3)
st4,res=req("GET","/v1/runs/"+rid+"/result")
if st4==200 and isinstance(res,dict):
    json.dump(res,open(out+"/run-result.json","w"),indent=1)
    cur={k:res.get(k) for k in ("scenario","mode","passed","scored","class","reason","repair_passed","fault_manifested","cleanup_error","model_usage") if k in res}
    cur["sections_present"]={k:(k in res) for k in ("baseline","verdict","fault_verdict","preservation","source_repair","diagnosis","fresh_work","acknowledged_work","stability","baseline_workload","repair_workload")}
    if "injections" in res: cur["injections_count"]=len(res["injections"])
    print("result:",json.dumps(cur))
    print("full result saved: "+out+"/run-result.json")
else:
    print("result unavailable (status %d); see record missing_evidence above"%st4)
st5,exp=req("GET","/v1/runs/"+rid+"/export")
if st5==200:
    json.dump(exp,open(out+"/run-export.json","w"))
    print("full history export saved: "+out+"/run-export.json")
else:
    print("export unavailable (status %d)"%st5)
PYEOF

"$OUT/korix" serve --config "$OUT/serve-config.json" --history "$OUT/korix-history" --token-file "$TOKEN_FILE" --listen 127.0.0.1:8123 > "$OUT/serve.log" 2>&1 & SERVE_PID=$!
python3 "$OUT/runclient.py"; rc=$?
if [ $rc -eq 2 ]; then
  LEAVE_RUNNING=1
  echo "SERVER LEFT RUNNING (pid $SERVE_PID, loopback only) for follow-up. Token file: $TOKEN_FILE. Report the lines above; do not rerun this script."
  SERVE_PID=""; exit 1
fi
if [ $rc -eq 1 ]; then
  tail -5 "$OUT/serve.log" | sed -E 's/[0-9a-f]{32,}/<redacted>/g' | grep -viE 'key|token|bearer|authorization' | head -5
  stop "run client"
fi
kill "$SERVE_PID" 2>/dev/null; wait "$SERVE_PID" 2>/dev/null; SERVE_PID=""
RID=""
[ -f "$OUT/.run_id" ] && RID=$(cat "$OUT/.run_id")
if [ -n "$RID" ] && [ -f "$OUT/korix-history/$RID/run.json" ]; then
  python3 -c "import json;r=json.load(open('$OUT/korix-history/$RID/run.json'));print('history record: state=%s cleanup=%s cancel_requested=%s missing_evidence=%s'%(r.get('state'),r.get('cleanup'),r.get('cancel_requested'),r.get('missing_evidence')))"
fi
[ $rc -eq 3 ] && stop "run ended without a terminal state before shutdown; report the history record line above"
echo "DONE - report the printed lines only (key and token are never printed)"
