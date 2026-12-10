import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import joblib
import pandas as pd
from train import CATS, NUMS

HERE = os.path.dirname(os.path.abspath(__file__))
OUT, DATA = os.path.join(HERE, "output"), os.path.join(HERE, "data")
MODEL = joblib.load(os.path.join(OUT, "model.joblib"))
METRICS = json.load(open(os.path.join(OUT, "metrics.json"), encoding="utf-8"))
CSV = {"acteurs.csv", "prestations.csv", "inscriptions.csv"}


def predire(d):
    ligne = {}
    for c in CATS:
        if d.get(c) not in METRICS["categories"][c]:
            raise ValueError("valeur invalide pour %s" % c)
        ligne[c] = d[c]
    for c in NUMS:
        try:
            v = float(d[c])
        except (KeyError, TypeError, ValueError):
            raise ValueError("nombre attendu pour %s" % c)
        if v < 0 or v > 100000:
            raise ValueError("valeur hors limites pour %s" % c)
        ligne[c] = v
    X = pd.DataFrame([ligne])[CATS + NUMS]
    p = MODEL.predict_proba(X)[0]
    probas = dict(zip(MODEL.classes_, (float(x) for x in p)))
    return {"prediction": max(probas, key=probas.get), "probabilites": probas}


class H(BaseHTTPRequestHandler):
    def _send(self, code, body, ctype="application/json; charset=utf-8", extra=None):
        if isinstance(body, (dict, list)):
            body = json.dumps(body, ensure_ascii=False).encode()
        elif isinstance(body, str):
            body = body.encode()
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        path = self.path.split("?")[0]
        if path in ("/", "/rapport", "/rapport.html"):
            self._send(200, open(os.path.join(OUT, "rapport.html"), "rb").read(), "text/html; charset=utf-8")
        elif path == "/api/metrics":
            self._send(200, METRICS)
        elif path.startswith("/data/") and path[6:] in CSV:
            self._send(200, open(os.path.join(DATA, path[6:]), "rb").read(), "text/csv; charset=utf-8",
                       {"Content-Disposition": "attachment; filename=" + path[6:]})
        else:
            self._send(404, {"error": "introuvable"})

    def do_POST(self):
        if self.path != "/api/predict":
            return self._send(404, {"error": "introuvable"})
        try:
            n = min(int(self.headers.get("Content-Length", 0)), 10000)
            self._send(200, predire(json.loads(self.rfile.read(n) or b"{}")))
        except ValueError as e:
            self._send(400, {"error": str(e)})

    def log_message(self, *a):
        pass


def serve(port=8002):
    print("Reporting et IA sur http://0.0.0.0:%d" % port, flush=True)
    ThreadingHTTPServer(("0.0.0.0", port), H).serve_forever()


if __name__ == "__main__":
    serve(int(os.environ.get("PORT", 8002)))
