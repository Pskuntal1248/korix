# Reference transport image, not a vendor agent. Select/pin an exact base image
# in the operator's prepared build inputs before reproducible experiments.
ARG PYTHON_BASE=python:3.12-alpine
FROM ${PYTHON_BASE}
ENV PYTHONDONTWRITEBYTECODE=1 PYTHONUNBUFFERED=1 TMPDIR=/work PYTHONPATH=/opt/korix
WORKDIR /opt/korix
COPY --chmod=0555 korix_adapter /opt/korix/korix_adapter
USER 65534:65534
# External client binaries and reviewed tool catalog must be packaged into a
# derived image before running. No installs, keys or host mounts at runtime.
ENTRYPOINT ["python3", "-m", "korix_adapter.supervisor"]
