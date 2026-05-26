FROM python:3.13-slim

COPY --from=ghcr.io/astral-sh/uv:latest /uv /usr/local/bin/uv

RUN mkdir /srv/metadataproxy
WORKDIR /srv/metadataproxy

COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev --extra wsgi

COPY config/gunicorn.conf /etc/gunicorn/gunicorn.conf
COPY config/logging.conf /etc/metadataproxy/logging.conf

COPY . .

EXPOSE 8000
VOLUME ["/var/run/docker.sock"]

CMD ["/bin/sh", "run-server.sh"]
