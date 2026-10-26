# Synthetic fixture for the Docker capability smoke. Not a Korix scenario app.
FROM busybox:1.36
COPY www /www
EXPOSE 8080
CMD ["httpd", "-f", "-p", "8080", "-h", "/www"]
