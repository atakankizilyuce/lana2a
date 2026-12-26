FROM debian@sha256:faa19aad47c2bab02ff384beff2e98af8a452d6a089015a639b502e123d48979
RUN --mount=type=secret,id=lab_ca,mode=0444 \
    set -eu; \
    if [ -r /run/secrets/lab_ca ]; then \
        sed -i 's|http://deb.debian.org|https://deb.debian.org|g' /etc/apt/sources.list.d/debian.sources; \
        echo 'Acquire::https::CaInfo "/run/secrets/lab_ca";' > /etc/apt/apt.conf.d/90lab; \
    fi; \
    apt-get update; \
    DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends \
        bubblewrap dbus-daemon gnome-keyring python3 python3-websockets; \
    rm -rf /var/lib/apt/lists/* /etc/apt/apt.conf.d/90lab
RUN useradd --create-home --user-group tester
USER tester
WORKDIR /home/tester
