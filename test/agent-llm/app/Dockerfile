# Synthetic app for the model-agent scenario. Behavior depends on APP_MODE.
FROM busybox:1.36
COPY www /www
RUN mkdir /empty
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
