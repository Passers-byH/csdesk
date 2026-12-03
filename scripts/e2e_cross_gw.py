#!/usr/bin/env python3
"""Cross-gateway E2E: user on gw-A (:3856), CS on gw-B (:3956)."""

from __future__ import annotations

import asyncio
import json
import time
import uuid
from urllib.parse import quote

import redis
import websockets

USER_WS = "ws://127.0.0.1:3856/ws"
CS_WS = "ws://127.0.0.1:3956/ws"
CS_ID = "cs-general-01"
USER_ID = f"e2e-user-{uuid.uuid4().hex[:8]}"
MARKER_U2C = f"e2e-u2c-{uuid.uuid4().hex[:6]}"
MARKER_C2U = f"e2e-c2u-{uuid.uuid4().hex[:6]}"


class Party:
    def __init__(self, name: str, url: str):
        self.name = name
        self.url = url
        self.ws = None
        self.events: list[dict] = []

    async def connect(self) -> None:
        self.ws = await websockets.connect(self.url, open_timeout=5)
        asyncio.create_task(self._reader())

    async def _reader(self) -> None:
        assert self.ws is not None
        try:
            async for message in self.ws:
                try:
                    self.events.append(json.loads(message))
                except Exception:
                    pass
        except Exception:
            pass

    async def send(self, env: dict) -> None:
        assert self.ws is not None
        payload = {"id": str(uuid.uuid4()), "ts": int(time.time() * 1000), **env}
        await self.ws.send(json.dumps(payload, ensure_ascii=False))

    async def wait_for(self, pred, timeout: float = 8.0, label: str = "event"):
        deadline = time.time() + timeout
        while time.time() < deadline:
            for ev in self.events:
                if pred(ev):
                    return ev
            await asyncio.sleep(0.05)
        recent = [(e.get("type"), (e.get("content") or "")[:40]) for e in self.events[-12:]]
        raise TimeoutError(f"{self.name} wait {label} timeout; recent={recent}")

    async def close(self) -> None:
        if self.ws:
            await self.ws.close()


async def amain() -> None:
    r = redis.Redis.from_url("redis://127.0.0.1:6379/0", decode_responses=True)

    user = Party("user", f"{USER_WS}?role=user&userId={quote(USER_ID)}&userName={quote('E2E访客')}")
    cs = Party("cs", f"{CS_WS}?role=cs&csId={quote(CS_ID)}&userId={quote(CS_ID)}&userName={quote('E2E客服')}")

    print(f"user={USER_ID} cs={CS_ID}")
    await user.connect()
    await cs.connect()

    await cs.send({"type": "join"})
    await cs.wait_for(lambda e: e.get("type") == "session", label="cs session")

    await user.send({"type": "join"})
    sess_ev = await user.wait_for(lambda e: e.get("type") == "session", label="user session")
    session_id = sess_ev.get("sessionId") or (sess_ev.get("meta") or {}).get("session", {}).get("id")
    if not session_id:
        raise RuntimeError(f"no session id in {sess_ev}")
    print(f"session={session_id}")

    await asyncio.sleep(0.3)
    u_route = r.get(f"csdesk:route:user:{USER_ID}")
    c_route = r.get(f"csdesk:route:cs:{CS_ID}")
    print(f"routes user->{u_route} cs->{c_route}")
    assert u_route == "gw-e2e-a", u_route
    assert c_route == "gw-e2e-b", c_route

    await user.send(
        {
            "type": "escalate",
            "sessionId": session_id,
            "content": "需要人工",
            "meta": {"skill": "general"},
        }
    )

    def assigned(ev: dict) -> bool:
        if ev.get("type") == "assign":
            return True
        if ev.get("type") == "system" and "客服" in (ev.get("content") or ""):
            return True
        return False

    try:
        await user.wait_for(assigned, timeout=10, label="assign to user")
    except TimeoutError:
        print("auto-assign missed on user; CS manual assign")
        await cs.send({"type": "assign", "sessionId": session_id, "meta": {"csId": CS_ID}})
        await user.wait_for(assigned, timeout=8, label="manual assign")

    # ensure CS side also saw assignment-ish traffic
    try:
        await cs.wait_for(
            lambda e: e.get("type") in ("assign", "escalate", "ack", "presence", "system"),
            timeout=5,
            label="cs signal",
        )
    except TimeoutError:
        await cs.send({"type": "assign", "sessionId": session_id, "meta": {"csId": CS_ID}})
        await asyncio.sleep(0.5)

    user.events.clear()
    cs.events.clear()

    await user.send({"type": "chat", "sessionId": session_id, "content": MARKER_U2C})
    hit = await cs.wait_for(
        lambda e: e.get("type") == "chat" and e.get("content") == MARKER_U2C,
        timeout=8,
        label="CS receives user chat",
    )
    print(f"PASS user->cs: {hit.get('content')}")

    await cs.send({"type": "chat", "sessionId": session_id, "content": MARKER_C2U})
    hit2 = await user.wait_for(
        lambda e: e.get("type") == "chat" and e.get("content") == MARKER_C2U,
        timeout=8,
        label="user receives CS chat",
    )
    print(f"PASS cs->user: {hit2.get('content')}")

    cs.events.clear()
    await user.send({"type": "typing", "sessionId": session_id})
    await cs.wait_for(lambda e: e.get("type") == "typing", timeout=5, label="CS typing")
    print("PASS typing user->cs")

    await user.close()
    await cs.close()
    print("ALL PASS")


if __name__ == "__main__":
    try:
        asyncio.run(amain())
    except Exception as e:
        print("FAIL:", e)
        raise
