"""Bounded HTTP transport shared by the provider adapters."""

import asyncio
from time import perf_counter

import httpx

from .contracts import ErrorKind, ProviderError


def _check_status(status: int) -> None:
    if status == 200:
        return
    if status == 429:
        kind = ErrorKind.RATE_LIMIT
    elif status == 408:
        kind = ErrorKind.TIMEOUT
    elif status in (404, 501):
        kind = ErrorKind.UNSUPPORTED
    elif status >= 500:
        kind = ErrorKind.TRANSIENT
    else:
        kind = ErrorKind.REJECTED
    raise ProviderError(kind, status)


async def post_chat(url: str, payload: dict, timeout: float, transport: httpx.AsyncBaseTransport | None,
                    *, headers: dict[str, str] | None = None) -> tuple[bytes, float]:
    start = perf_counter()
    try:
        async with asyncio.timeout(timeout):
            async with httpx.AsyncClient(
                transport=transport, trust_env=False, follow_redirects=False,
                timeout=timeout,
            ) as client:
                async with client.stream(
                    "POST", url, json=payload, headers=headers
                ) as response:
                    _check_status(response.status_code)
                    data = bytearray()
                    async for chunk in response.aiter_bytes():
                        if len(data) + len(chunk) > 1_048_576:
                            raise ProviderError(ErrorKind.INVALID_RESPONSE)
                        data.extend(chunk)
    except (TimeoutError, httpx.TimeoutException):
        raise ProviderError(ErrorKind.TIMEOUT) from None
    except httpx.HTTPError:
        raise ProviderError(ErrorKind.TRANSIENT) from None
    return bytes(data), (perf_counter() - start) * 1000
