# bash needed for pipefail
SHELL := /bin/bash

test: test_lint test_unit

test_lint:
	uv run ruff check .

test_unit:
	uv run pytest

fmt:
	uv run ruff format .
