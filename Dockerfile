# Everything that building and testing Refit needs, for any computer with Docker: "make container". The project itself is not in here. The container
# sees its folder, and may only write to build/ and web/firmware/. Debian 13 stays with clang 19, so the same source gives the same firmware on every computer.
FROM golang:1.27-trixie@sha256:9e90ede802d84ae4c908cea5ebd9751386bd5c925d94e51c45b38844341e4e50

RUN apt-get update \
 && apt-get install -y --no-install-recommends clang-19 libunicorn-dev pkg-config chromium nodejs \
 && git config --system --add safe.directory /refit \
 && mkdir -m 777 /home/refit

# Docker does not let the browser make a sandbox of its own, and here it only opens our own pages.
RUN echo 'export CHROMIUM_FLAGS="$CHROMIUM_FLAGS --no-sandbox"' > /etc/chromium.d/refit

ENV G90_CC=clang-19 HOME=/home/refit GOCACHE=/home/refit/go-build GOMODCACHE=/home/refit/go-mod
WORKDIR /refit
CMD ["make"]
