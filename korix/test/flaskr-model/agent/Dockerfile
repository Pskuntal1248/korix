# Dependencies installed at image build, no model key or network at agent runtime.
FROM python:3.12-slim
COPY requirements.txt /agent/requirements.txt
RUN pip install --no-cache-dir -r /agent/requirements.txt
COPY agent.py /agent/agent.py
