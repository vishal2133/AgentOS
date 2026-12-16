"""Keep worker credentials and model traffic on fixed, separate destinations."""
import os


def jobs_url(port: int) -> str:
    host = "api" if os.getenv("AGENTOS_CONTAINER") == "1" else "127.0.0.1"
    return f"http://{host}:{port}/internal/jobs/"


def ollama_url() -> str:
    host = "host.docker.internal" if os.getenv("AGENTOS_CONTAINER") == "1" else "127.0.0.1"
    return f"http://{host}:11434"
