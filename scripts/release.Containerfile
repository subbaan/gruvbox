# The build machine for portable releases: AlmaLinux 8 has glibc 2.28, so what
# is built here runs on any distribution from 2018 on. Used by release.sh.
FROM docker.io/library/almalinux:8
RUN dnf -y -q install gcc pkgconf-pkg-config tar gzip binutils findutils \
      mesa-libGL-devel libX11-devel libXcursor-devel libXrandr-devel \
      libXinerama-devel libXi-devel libXxf86vm-devel alsa-lib-devel \
    && dnf clean all
ARG GO=go1.27.5.linux-amd64.tar.gz
ARG GO_SHA256=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91
RUN curl -fsSLo /tmp/$GO https://go.dev/dl/$GO \
    && echo "$GO_SHA256  /tmp/$GO" | sha256sum -c - \
    && tar -C /usr/local -xzf /tmp/$GO && rm /tmp/$GO
ENV PATH=/usr/local/go/bin:/usr/bin:/bin GOTOOLCHAIN=local GOPATH=/cache/go GOCACHE=/cache/build
WORKDIR /src
