FROM python:3.12-alpine
RUN apk add --no-cache postgresql16-client
WORKDIR /app
COPY app.py /app/app.py
CMD ["python", "/app/app.py"]
