from http.server import BaseHTTPRequestHandler, HTTPServer

import numpy as np
from cryptography.fernet import Fernet


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        token = Fernet.generate_key().decode()[:8]
        body = f"numpy={np.__version__} token={token}\n".encode()
        self.send_response(200)
        self.end_headers()
        self.wfile.write(body)


if __name__ == "__main__":
    HTTPServer(("0.0.0.0", 8000), Handler).serve_forever()
