# Synthetic app for the scripted-agent control-plane check. Behavior depends on
# APP_MODE. Separate from the other fixtures on purpose.
FROM busybox:1.36
COPY www /www
RUN mkdir /empty
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
