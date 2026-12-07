import os
from http.server import BaseHTTPRequestHandler, HTTPServer

# 依赖必须真实安装成功：导入失败则进程起不来，e2e 的 HTTP 断言即失败
import idna
import six


class H(BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200)
        self.end_headers()
        self.wfile.write(
            ("ok from python fixture idna=%s six=%s\n" % (idna.__version__, six.__version__)).encode()
        )


if __name__ == "__main__":
    HTTPServer(("0.0.0.0", int(os.environ.get("PORT", 8080))), H).serve_forever()
