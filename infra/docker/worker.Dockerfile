FROM python:3.12-slim
ENV PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1
WORKDIR /app
COPY apps/worker/requirements.txt .
RUN python -m pip install --no-cache-dir -r requirements.txt && python -m pip check
COPY apps/worker/gateway/ ./gateway/
USER 65534:65534
ENTRYPOINT ["python","-m","gateway.run","--watch"]
