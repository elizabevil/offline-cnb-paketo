from importlib.metadata import version

import blinker
from flask import Flask, jsonify
import requests

app = Flask(__name__)


@app.get("/healthz")
def healthz():
    return jsonify(
        ok=True,
        blinker=version("blinker"),
        requests=version("requests"),
    )


@app.get("/signal")
def signal():
    # 真的用到 blinker：vendor 目录里的包若没装成功，这里会 500
    sig = blinker.Signal("fixture")
    seen = []
    sig.connect(lambda sender, **kw: seen.append(kw.get("n")))
    sig.send(app, n=1)
    return jsonify(sent=seen)


if __name__ == "__main__":
    app.run(host="0.0.0.0", port=8000)
