# Synthetic fixture whose behavior depends on one environment variable, for
# the live config_failure test. Separate from ../fixture so that fixture (and
# its TERM-forwarding entrypoint) stays as the user left it.
FROM busybox:1.36
COPY www /www
RUN mkdir /empty
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
