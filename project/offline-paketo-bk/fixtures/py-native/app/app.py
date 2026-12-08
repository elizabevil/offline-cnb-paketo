import os
from http.server import BaseHTTPRequestHandler, HTTPServer
from importlib.metadata import version

import markupsafe

# 必须是 requirements 里 pin 的版本：池子里还有 3.0.4，选错会立刻暴露
EXPECTED = "2.1.5"


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        got = version("markupsafe")
        ok = got == EXPECTED
        body = f"markupsafe={got} expected={EXPECTED} ok={ok}\n".encode()
        self.send_response(200 if ok else 500)
        self.end_headers()
        self.wfile.write(body)


if __name__ == "__main__":
    assert markupsafe.__name__
    HTTPServer(("0.0.0.0", int(os.environ.get("PORT", 8000))), Handler).serve_forever()
