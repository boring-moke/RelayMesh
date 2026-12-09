"""RelayMesh Local Control API v1 — Zero-Dependency Python 3 SDK.

Uses only the Python standard library (`urllib.request`, `json`, `contextlib`).

Example:
    from relaymesh_sdk import RelayMeshClient

    client = RelayMeshClient(api_key="rmk_...")
    nodes = client.list_nodes(status="online")
    with client.channel_proxy(nodes[0]["id"]) as proxy:
        opener = proxy.urllib_opener()
        print(opener.open("https://ipinfo.io/json", timeout=15).read().decode())
"""

from __future__ import annotations

import contextlib
import dataclasses
import json
import os
import urllib.error
import urllib.parse
import urllib.request
from typing import Any, Dict, Iterator, List, Optional


class RelayMeshAPIError(RuntimeError):
    """Raised when the RelayMesh Local Control API returns a non-2xx response."""

    def __init__(self, status: int, message: str, payload: Any = None) -> None:
        super().__init__(f"RelayMesh API error ({status}): {message}")
        self.status = status
        self.payload = payload


@dataclasses.dataclass(frozen=True)
class ChannelProxy:
    """Active local proxy endpoints bound to a specific remote RelayMesh node."""

    node_id: str
    local_port: int
    proxy_url: str
    socks_proxy_url: str
    http_proxy_url: str
    unified_proxy_url: str = ""

    def requests_proxies(self) -> Dict[str, str]:
        """Return a dict ready for `requests.get(url, proxies=proxy.requests_proxies())`."""
        return {
            "http": self.http_proxy_url or self.proxy_url,
            "https": self.http_proxy_url or self.proxy_url,
        }

    def env_dict(self) -> Dict[str, str]:
        """Return environment variables ready for subprocess injection."""
        env = {
            "HTTP_PROXY": self.http_proxy_url or self.proxy_url,
            "HTTPS_PROXY": self.http_proxy_url or self.proxy_url,
            "ALL_PROXY": self.socks_proxy_url or self.proxy_url,
            "http_proxy": self.http_proxy_url or self.proxy_url,
            "https_proxy": self.http_proxy_url or self.proxy_url,
            "all_proxy": self.socks_proxy_url or self.proxy_url,
            "RELAYMESH_NODE_ID": self.node_id,
            "RELAYMESH_PORT": str(self.local_port),
            "RELAYMESH_PROXY_URL": self.proxy_url,
        }
        if self.unified_proxy_url:
            env["RELAYMESH_UNIFIED_PROXY_URL"] = self.unified_proxy_url
        return env

    def urllib_opener(self) -> urllib.request.OpenerDirector:
        """Build a stdlib urllib OpenerDirector routing HTTP/HTTPS through this node's channel."""
        handler = urllib.request.ProxyHandler(self.requests_proxies())
        return urllib.request.build_opener(handler)


class RelayMeshClient:
    """Zero-dependency HTTP client for the RelayMesh Local Control API v1."""

    def __init__(
        self,
        api_key: Optional[str] = None,
        base_url: str = "http://127.0.0.1:19800",
        timeout: float = 15.0,
    ) -> None:
        self.base_url = base_url.rstrip("/")
        self.api_key = (api_key or os.environ.get("RELAYMESH_API_KEY", "")).strip()
        self.timeout = timeout

    @classmethod
    def from_key_file(
        cls,
        key_file_path: str,
        base_url: str = "http://127.0.0.1:19800",
        timeout: float = 15.0,
    ) -> "RelayMeshClient":
        """Instantiate a client by reading the persisted `<dataDir>/api_key.txt` file."""
        with open(key_file_path, "r", encoding="utf-8") as fh:
            key = fh.read().strip()
        return cls(api_key=key, base_url=base_url, timeout=timeout)

    def _request(
        self,
        method: str,
        path: str,
        body: Optional[Dict[str, Any]] = None,
        params: Optional[Dict[str, Any]] = None,
        auth: bool = True,
    ) -> Any:
        url = f"{self.base_url}{path}"
        if params:
            filtered = {k: str(v) for k, v in params.items() if v is not None and v != ""}
            if filtered:
                url = f"{url}?{urllib.parse.urlencode(filtered)}"

        headers: Dict[str, str] = {"Accept": "application/json"}
        if auth and self.api_key:
            headers["Authorization"] = f"Bearer {self.api_key}"

        data_bytes: Optional[bytes] = None
        if body is not None:
            data_bytes = json.dumps(body).encode("utf-8")
            headers["Content-Type"] = "application/json"

        req = urllib.request.Request(url, data=data_bytes, headers=headers, method=method)
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as resp:
                raw = resp.read().decode("utf-8")
                if not raw:
                    return {}
                return json.loads(raw)
        except urllib.error.HTTPError as exc:
            err_body = exc.read().decode("utf-8", errors="replace")
            payload: Any = err_body
            msg = exc.reason or err_body
            try:
                parsed = json.loads(err_body)
                payload = parsed
                if isinstance(parsed, dict) and "error" in parsed:
                    msg = str(parsed["error"])
            except json.JSONDecodeError:
                pass
            raise RelayMeshAPIError(exc.code, msg, payload) from exc

    # --- System ---

    def health(self) -> Dict[str, Any]:
        return self._request("GET", "/api/v1/health", auth=False)

    def get_stats(self) -> Dict[str, Any]:
        return self._request("GET", "/api/v1/stats")

    def get_logs(self, limit: int = 100) -> List[Dict[str, Any]]:
        res = self._request("GET", "/api/v1/logs", params={"limit": limit})
        return res.get("logs", [])

    # --- Nodes & Channels ---

    def list_nodes(
        self,
        status: Optional[str] = None,
        group: Optional[str] = None,
        tag: Optional[str] = None,
        q: Optional[str] = None,
    ) -> List[Dict[str, Any]]:
        res = self._request(
            "GET",
            "/api/v1/nodes",
            params={"status": status, "group": group, "tag": tag, "q": q},
        )
        return res.get("nodes", [])

    def get_node(self, node_id: str) -> Dict[str, Any]:
        return self._request("GET", f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}")

    def update_node(self, node_id: str, update: Dict[str, Any]) -> Dict[str, Any]:
        return self._request(
            "PATCH",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}",
            body=update,
        )

    def allocate_node_port(
        self, node_id: str, preferred_port: Optional[int] = None
    ) -> Dict[str, Any]:
        payload: Dict[str, Any] = {}
        if preferred_port is not None:
            payload["preferredPort"] = preferred_port
        return self._request(
            "POST",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}/port",
            body=payload,
        )

    def release_node_port(self, node_id: str) -> Dict[str, Any]:
        return self._request(
            "DELETE",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}/port",
        )

    def probe_node(self, node_id: str) -> Dict[str, Any]:
        return self._request(
            "POST",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}/probe",
        )

    def test_node_channel(
        self, node_id: str, target_url: Optional[str] = None
    ) -> Dict[str, Any]:
        payload = {"targetUrl": target_url} if target_url else {}
        return self._request(
            "POST",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}/test",
            body=payload,
        )

    def get_node_logs(self, node_id: str, limit: int = 100) -> List[Dict[str, Any]]:
        res = self._request(
            "GET",
            f"/api/v1/nodes/{urllib.parse.quote(node_id, safe='')}/logs",
            params={"limit": limit},
        )
        return res.get("logs", [])

    @contextlib.contextmanager
    def channel_proxy(
        self,
        node_id: str,
        preferred_port: Optional[int] = None,
        release_on_exit: bool = False,
    ) -> Iterator[ChannelProxy]:
        """Context manager ensuring a dedicated local proxy port for `node_id`.

        Usage:
            with client.channel_proxy("node-tokyo-01", release_on_exit=True) as proxy:
                print(proxy.http_proxy_url, proxy.socks_proxy_url)
        """
        alloc = self.allocate_node_port(node_id, preferred_port=preferred_port)
        proxy = ChannelProxy(
            node_id=alloc.get("nodeId", node_id),
            local_port=int(alloc.get("localPort", 0)),
            proxy_url=alloc.get("proxyUrl", ""),
            socks_proxy_url=alloc.get("socksProxyUrl", alloc.get("proxyUrl", "")),
            http_proxy_url=alloc.get("httpProxyUrl", ""),
            unified_proxy_url=alloc.get("unifiedProxyUrl", ""),
        )
        try:
            yield proxy
        finally:
            if release_on_exit:
                try:
                    self.release_node_port(node_id)
                except RelayMeshAPIError:
                    pass

    # --- Apps & Instances ---

    def list_apps(self) -> List[Dict[str, Any]]:
        res = self._request("GET", "/api/v1/apps")
        return res.get("apps", [])

    def save_app(self, app_template: Dict[str, Any]) -> Dict[str, Any]:
        return self._request("POST", "/api/v1/apps", body=app_template)

    def delete_app(self, app_id: str) -> Dict[str, Any]:
        return self._request("DELETE", f"/api/v1/apps/{urllib.parse.quote(app_id, safe='')}")

    def list_instances(
        self, node_id: Optional[str] = None, status: Optional[str] = None
    ) -> List[Dict[str, Any]]:
        res = self._request(
            "GET",
            "/api/v1/instances",
            params={"nodeId": node_id, "status": status},
        )
        return res.get("instances", [])

    def launch_instance(
        self,
        app_id: str,
        node_id: str,
        start_url: Optional[str] = None,
        extra_args: Optional[List[str]] = None,
    ) -> Dict[str, Any]:
        payload: Dict[str, Any] = {"appId": app_id, "nodeId": node_id}
        if start_url:
            payload["startUrl"] = start_url
        if extra_args:
            payload["extraArgs"] = extra_args
        return self._request("POST", "/api/v1/instances/launch", body=payload)

    def stop_instance(self, instance_id: str) -> Dict[str, Any]:
        return self._request(
            "DELETE",
            f"/api/v1/instances/{urllib.parse.quote(instance_id, safe='')}",
        )

    # --- Extensions & Events ---

    def list_extensions(self) -> List[Dict[str, Any]]:
        res = self._request("GET", "/api/v1/extensions")
        return res.get("extensions", [])

    def register_extension(self, manifest: Dict[str, Any]) -> Dict[str, Any]:
        return self._request("POST", "/api/v1/extensions", body=manifest)

    def update_extension(self, extension_id: str, patch: Dict[str, Any]) -> Dict[str, Any]:
        return self._request(
            "PATCH",
            f"/api/v1/extensions/{urllib.parse.quote(extension_id, safe='')}",
            body=patch,
        )

    def delete_extension(self, extension_id: str) -> Dict[str, Any]:
        return self._request(
            "DELETE",
            f"/api/v1/extensions/{urllib.parse.quote(extension_id, safe='')}",
        )

    def invoke_action(
        self,
        extension_id: str,
        action_id: str,
        node_id: Optional[str] = None,
        params: Optional[Dict[str, Any]] = None,
    ) -> Dict[str, Any]:
        payload: Dict[str, Any] = {}
        if node_id:
            payload["nodeId"] = node_id
        if params:
            payload["params"] = params
        return self._request(
            "POST",
            f"/api/v1/extensions/{urllib.parse.quote(extension_id, safe='')}"
            f"/actions/{urllib.parse.quote(action_id, safe='')}",
            body=payload,
        )

    def get_recent_events(
        self, limit: int = 50, event_type: Optional[str] = None
    ) -> List[Dict[str, Any]]:
        res = self._request(
            "GET",
            "/api/v1/events/recent",
            params={"limit": limit, "type": event_type},
        )
        return res.get("events", [])
