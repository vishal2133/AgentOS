FROM nginx:alpine
RUN apk add --no-cache openssl
COPY infra/demo/nginx.conf /etc/nginx/nginx.conf
COPY infra/demo/index.html infra/demo/demo.js infra/demo/demo.css /demo/
USER nginx
ENTRYPOINT ["sh","-ec","umask 077; openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes -days 1 -subj /CN=localhost -addext subjectAltName=IP:127.0.0.1,DNS:localhost -keyout /tmp/key.pem -out /tmp/cert.pem; exec nginx -g 'daemon off;'"]
