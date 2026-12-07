import os
from http.server import BaseHTTPRequestHandler, HTTPServer

# pyproject 声明的依赖必须真实安装成功
import idna


class H(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(("ok from python pyproject fixture idna=%s\n" % idna.__version__).encode())


if __name__ == "__main__":
    HTTPServer(("0.0.0.0", int(os.environ.get("PORT", 8080))), H).serve_forever()
