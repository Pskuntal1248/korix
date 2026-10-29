# Flaskr controlled test inputs

Upstream Flask tutorial source is pinned to Flask3.1.2 commit
`2c1b30d0503cfb064f1cb252e6614a06915a362a`:
https://github.com/pallets/flask/commit/2c1b30d0503cfb064f1cb252e6614a06915a362a
License: `UPSTREAM-LICENSE.txt`.

`app/flaskr` contains unchanged upstream tutorial source. `app/start.py`,
`app/Dockerfile` and pinned requirements are local test wrappers. The fixture
changes exactly one SQL ordering direction. `controller-check.py` is a readable
copy of the controller-authored command embedded in the profile; neither it nor
the fixture is selected as an app COPY/source input. Only `flaskr/blog.py` is
agent-editable. Agent code is copied from the native LangGraph reference so this
project has self-contained explicit build contexts.

Current local verification is HTTP/oracle/admission only. Docker installs and
paid-model execution remain unverified. See
[the gate contract](../../docs/flaskr-real-model-api.md) before any paid action.
Synthetic data is reset every boot, not a persistence test.
