# Build Requirements

RestoreLab uses the Docker SDK for Go, which requires CGO.

## Debian / Ubuntu

    sudo apt install -y build-essential libc6-dev

## Fedora / RHEL

    sudo dnf install -y gcc glibc-devel

## macOS

    xcode-select --install

## Verify

    go version                # >= 1.26.0
    go env CGO_ENABLED        # must be 1
    ls /usr/include/pthread.h # Linux only
