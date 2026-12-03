from docopt import docopt

USAGE = """usage: app.py [--port=<p>]"""

if __name__ == "__main__":
    args = docopt(USAGE)
    print("port", args["--port"])
