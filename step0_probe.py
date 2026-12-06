#!/usr/bin/env python3
"""Step 0 探针：验证 Spotify 官方桌面端 PKCE 登录、pathfinder 查询与 color-lyrics 歌词接口连通性。"""

import base64
import hashlib
import http.server
import json
import os
import secrets
import sys
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

CLIENT_ID = "65b708073fc0480ea92a077233ca87bd"
PORT = 5588
REDIRECT_URI = f"http://127.0.0.1:{PORT}/login"
SCOPES = " ".join([
    "app-remote-control",
    "playlist-modify",
    "playlist-modify-private",
    "playlist-modify-public",
    "playlist-read",
    "playlist-read-collaborative",
    "playlist-read-private",
    "streaming",
    "ugc-image-upload",
    "user-follow-modify",
    "user-follow-read",
    "user-library-modify",
    "user-library-read",
    "user-modify",
    "user-modify-playback-state",
    "user-modify-private",
    "user-personalized",
    "user-read-birthdate",
    "user-read-currently-playing",
    "user-read-email",
    "user-read-play-history",
    "user-read-playback-position",
    "user-read-playback-state",
    "user-read-private",
    "user-read-recently-played",
    "user-top-read",
])

QUERY_URL = "https://api-partner.spotify.com/pathfinder/v2/query"
SPCLIENT_URL = "https://spclient.wg.spotify.com"

QUERIES = {
    "profileAttributes": "53bcb064f6cd18c23f752bc324a791194d20df612d8e1239c735144ab0399ced",
    "home": "3357ffed7961629ba92b4e0a41514e4d5004a14355c964c23ce442205c9e44a1",
    "searchTracks": "bc1ca2fcd0ba1013a0fc88e6cc4f190af501851e3dafd3e1ef85840297694428",
}

CACHE_FILE = Path.home() / ".cache" / "lento" / "step0_token.json"


def b64url(data: bytes) -> str:
    return base64.urlsafe_b64encode(data).rstrip(b"=").decode("ascii")


def pkce_login() -> dict:
    verifier = b64url(secrets.token_bytes(32))
    challenge = b64url(hashlib.sha256(verifier.encode("ascii")).digest())
    state = b64url(secrets.token_bytes(16))

    params = urllib.parse.urlencode({
        "client_id": CLIENT_ID,
        "response_type": "code",
        "redirect_uri": REDIRECT_URI,
        "code_challenge_method": "S256",
        "code_challenge": challenge,
        "state": state,
        "scope": SCOPES,
    })
    auth_url = f"https://accounts.spotify.com/authorize?{params}"

    result = {}

    class Handler(http.server.BaseHTTPRequestHandler):
        def do_GET(self):
            parsed = urllib.parse.urlparse(self.path)
            if parsed.path != "/login":
                self.send_response(404)
                self.end_headers()
                return
            qs = urllib.parse.parse_qs(parsed.query)
            result["code"] = qs.get("code", [None])[0]
            result["state"] = qs.get("state", [None])[0]
            result["error"] = qs.get("error", [None])[0]
            self.send_response(200)
            self.send_header("Content-Type", "text/html; charset=utf-8")
            self.end_headers()
            self.wfile.write("<h3>lento Step 0 登录成功，请回到终端查看测试结果。</h3>".encode("utf-8"))

        def log_message(self, format, *args):
            pass

    server = http.server.HTTPServer(("127.0.0.1", PORT), Handler)
    print("\n请在浏览器打开以下链接完成 Spotify 授权登录：\n")
    print(auth_url)
    print("\n等待回调 http://127.0.0.1:5588/login ...")
    server.handle_request()
    server.server_close()

    if result.get("error") or not result.get("code"):
        raise RuntimeError(f"授权失败: {result}")
    if result.get("state") != state:
        raise RuntimeError("state 校验失败")

    body = urllib.parse.urlencode({
        "client_id": CLIENT_ID,
        "grant_type": "authorization_code",
        "code": result["code"],
        "redirect_uri": REDIRECT_URI,
        "code_verifier": verifier,
    }).encode("utf-8")

    req = urllib.request.Request(
        "https://accounts.spotify.com/api/token",
        data=body,
        headers={"Content-Type": "application/x-www-form-urlencoded"},
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=20) as resp:
        tokens = json.loads(resp.read().decode("utf-8"))

    CACHE_FILE.parent.mkdir(parents=True, exist_ok=True)
    CACHE_FILE.write_text(json.dumps(tokens, indent=2), encoding="utf-8")
    return tokens


def load_or_login() -> str:
    if CACHE_FILE.exists():
        try:
            tokens = json.loads(CACHE_FILE.read_text(encoding="utf-8"))
            if tokens.get("access_token"):
                print(f"使用缓存凭据: {CACHE_FILE}")
                return tokens["access_token"]
        except Exception:
            pass
    tokens = pkce_login()
    return tokens["access_token"]


DEFAULT_UA = (
    "Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)


def pathfinder_query(token: str, name: str, variables: dict) -> dict:
    payload = json.dumps({
        "variables": variables,
        "operationName": name,
        "extensions": {
            "persistedQuery": {
                "version": 1,
                "sha256Hash": QUERIES[name],
            }
        },
    }).encode("utf-8")
    req = urllib.request.Request(
        QUERY_URL,
        data=payload,
        headers={
            "Authorization": f"Bearer {token}",
            "Content-Type": "application/json",
            "Accept": "application/json",
            "Accept-Language": "zh-CN",
            "User-Agent": DEFAULT_UA,
        },
        method="POST",
    )
    with urllib.request.urlopen(req, timeout=20) as resp:
        return json.loads(resp.read().decode("utf-8"))


def get_lyrics(token: str, track_id: str) -> dict:
    url = f"{SPCLIENT_URL}/color-lyrics/v2/track/{track_id}?format=json&vocalRemoval=false&market=from_token"
    req = urllib.request.Request(
        url,
        headers={
            "Authorization": f"Bearer {token}",
            "Accept": "application/json",
            "app-platform": "WebPlayer",
            "User-Agent": DEFAULT_UA,
        },
        method="GET",
    )
    with urllib.request.urlopen(req, timeout=20) as resp:
        return json.loads(resp.read().decode("utf-8"))


def main():
    token = load_or_login()

    print("\n[1/3] 测试 pathfinder: profileAttributes ...")
    try:
        prof = pathfinder_query(token, "profileAttributes", {})
        me = prof.get("data", {}).get("me", {}).get("profile", {})
        print(" -> 账号:", me.get("name"), f"(username: {me.get('username')})")
    except urllib.error.HTTPError as e:
        print(f" -> HTTP {e.code}: {e.read().decode('utf-8', errors='replace')}")

    print("\n[2/3] 测试 pathfinder: searchTracks ('夜曲') ...")
    first_track_id = "2P5c2lK3yH6fK5K0c0G0K8"  # 兜底测试曲目
    try:
        search_res = pathfinder_query(token, "searchTracks", {
            "searchTerm": "夜曲",
            "offset": 0,
            "limit": 5,
            "numberOfTopResults": 5,
            "includeAudiobooks": False,
            "includePreReleases": False,
        })
        items = search_res.get("data", {}).get("searchV2", {}).get("tracksV2", {}).get("items", [])
        print(f" -> 返回 {len(items)} 首歌曲")
        for idx, item in enumerate(items[:3], 1):
            data = item.get("item", {}).get("data", {})
            uri = data.get("uri", "")
            name = data.get("name", "")
            print(f"    {idx}. {name} ({uri})")
            if idx == 1 and uri.startswith("spotify:track:"):
                first_track_id = uri.split(":")[-1]
    except urllib.error.HTTPError as e:
        print(f" -> HTTP {e.code}: {e.read().decode('utf-8', errors='replace')}")

    print(f"\n[3/3] 测试 spclient: color-lyrics ({first_track_id}) ...")
    try:
        lyr = get_lyrics(token, first_track_id)
        lines = lyr.get("lyrics", {}).get("lines", [])
        sync_type = lyr.get("lyrics", {}).get("syncType")
        print(f" -> 同步类型: {sync_type}, 歌词行数: {len(lines)}")
        for line in lines[:3]:
            print(f"    [{line.get('startTimeMs')}ms] {line.get('words')}")
    except urllib.error.HTTPError as e:
        print(f" -> HTTP {e.code}: {e.read().decode('utf-8', errors='replace')}")


if __name__ == "__main__":
    try:
        main()
    except urllib.error.HTTPError as e:
        print(f"\nHTTP 错误 {e.code}: {e.read().decode('utf-8', errors='replace')}", file=sys.stderr)
        sys.exit(1)
    except Exception as e:
        print(f"\n运行失败: {e}", file=sys.stderr)
        sys.exit(1)
