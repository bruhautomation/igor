# The program is built beforehand, see .github/workflows/app.yml
FROM scratch
ARG TARGETARCH
COPY igorpanel-${TARGETARCH} /igorpanel
COPY programs /programs
COPY LICENSE NOTICE /
CMD ["/igorpanel"]
