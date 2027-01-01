# The program is built beforehand, see .github/workflows/release.yml
FROM scratch
ARG TARGETARCH
COPY igorpanel-${TARGETARCH} /igorpanel
COPY programs /programs
COPY LICENSE NOTICE CHANGELOG.md /
CMD ["/igorpanel"]
