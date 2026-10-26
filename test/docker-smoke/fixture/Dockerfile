# Synthetic fixture for the Docker capability smoke. Not a Korix scenario app.
FROM busybox:1.36
COPY www /www
COPY entrypoint.sh /entrypoint.sh
RUN chmod +x /entrypoint.sh
EXPOSE 8080
ENTRYPOINT ["/entrypoint.sh"]
