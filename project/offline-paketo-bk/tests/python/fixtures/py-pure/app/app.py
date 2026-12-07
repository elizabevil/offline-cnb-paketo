from flask import Flask, jsonify
import requests

app = Flask(__name__)


@app.get("/healthz")
def healthz():
    return jsonify(ok=True, requests=requests.__version__)


if __name__ == "__main__":
    app.run(host="0.0.0.0", port=8000)
