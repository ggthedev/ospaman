# A throwaway Linux machine for the README demo: a plain Debian with zsh and a user called "demo", so
# the recording shows neither your files nor the software installed on your computer.
# Build it with `make demo-image` (it needs the ospaman binary next to this file).
FROM debian:bookworm-slim
RUN apt-get update \
 && apt-get install -y --no-install-recommends zsh \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --create-home --shell /bin/zsh demo
COPY run.sh /opt/demo/run.sh
COPY ospaman /usr/local/bin/ospaman
USER demo
ENV DEMO_HOME=/home/demo OSPAMAN=/usr/local/bin/ospaman TERM=xterm-256color
ENTRYPOINT ["/opt/demo/run.sh"]
