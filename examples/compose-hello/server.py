from http.server import BaseHTTPRequestHandler, HTTPServer


class Handler(BaseHTTPRequestHandler):
    def do_GET(self):
        body = b"hello from docker-paas compose\n"
        self.send_response(200)
        self.send_header("content-type", "text/plain; charset=utf-8")
        self.send_header("content-length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)
        print("request", self.path, flush=True)


if __name__ == "__main__":
    print("compose hello server started", flush=True)
    HTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
