FROM mcr.microsoft.com/devcontainers/base:trixie

# The shells the completion tests use; a test skips itself where its shell is
# missing. The base image already has bash-completion and zsh.
RUN apt-get update \
    && apt-get install --yes --no-install-recommends fish \
    && rm -rf /var/lib/apt/lists/*
