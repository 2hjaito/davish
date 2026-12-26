# Local SSH server for integration tests only. Never expose it outside localhost.
# systemd runs as PID 1 so Services and Logs tests talk to a real systemctl
# and journald (.claude/docs/adr/0005-systemd-test-sshd.md).
# busybox's whole root to build the test containers from, with no registry
# pull when tests run (.claude/docs/adr/0006-docker-in-test-sshd.md).
FROM busybox:1.37 AS busybox

# MongoDB 8.0 and newer refuse to start on Linux 6.19 and newer
# (SERVER-121912), which GitHub's runners now use; containers share the
# host's kernel. The server comes from 7.0, which runs there; the shell
# and the dump tools stay current.
FROM mongo:7.0 AS mongo7

FROM ubuntu:24.04

ENV container=docker

# Ubuntu's mirrors drop connections and serve 404s mid-sync now and then;
# apt tries each download again, with growing delays, instead of failing
# the build and the CI run with it.
RUN printf 'Acquire::Retries "8";\nAcquire::Retries::Delay "true";\nAcquire::http::Timeout "30";\n' \
      > /etc/apt/apt.conf.d/80-davish-retries

# A closer mirror, when given: CI passes Azure's, next to GitHub's runners,
# where archive.ubuntu.com can take a minute per index.
ARG UBUNTU_MIRROR=
RUN if [ -n "$UBUNTU_MIRROR" ]; then \
      sed -i "s|http://archive.ubuntu.com/ubuntu|$UBUNTU_MIRROR|g; s|http://security.ubuntu.com/ubuntu|$UBUNTU_MIRROR|g" \
        /etc/apt/sources.list.d/ubuntu.sources; \
    fi

RUN apt-get update \
 && apt-get install -y --no-install-recommends systemd systemd-sysv dbus polkitd \
      openssh-server procps zip nginx docker.io cron curl git sudo acl \
 && rm -rf /var/lib/apt/lists/* \
 && useradd -m -s /bin/bash -G systemd-journal tester \
 && rm -f /etc/ssh/ssh_host_*

# Nothing a container needs: consoles, device manager, kernel mounts.
RUN systemctl mask getty.target console-getty.service systemd-udevd.service \
      systemd-udev-trigger.service systemd-remount-fs.service sys-kernel-debug.mount \
      sys-kernel-tracing.mount systemd-modules-load.service \
 && systemctl disable ssh.socket \
 && systemctl enable ssh.service

# Fixed host key so tests can pin it instead of skipping verification.
COPY keys/host_ed25519 /etc/ssh/ssh_host_ed25519_key
COPY keys/client_ed25519.pub /home/tester/.ssh/authorized_keys
COPY sshd_config /etc/ssh/sshd_config.d/davish-test.conf

RUN chmod 600 /etc/ssh/ssh_host_ed25519_key \
 && chown -R tester:tester /home/tester/.ssh \
 && chmod 700 /home/tester/.ssh \
 && chmod 600 /home/tester/.ssh/authorized_keys

# tester owns nginx's config, so Editor and Nginx tests have a real /etc
# file to change, and plays an admin who may test and reload nginx: it can
# write the pid file nginx -t opens and the logs, and polkit lets it reload
# nginx.service. Test container only.
RUN chown -R tester:tester /etc/nginx /var/log/nginx
COPY sites/ /etc/nginx/sites-available/
RUN mkdir -p /srv/davish-site && echo 'davish site' > /srv/davish-site/davish.html \
 && ln -s /etc/nginx/sites-available/davish-site /etc/nginx/sites-enabled/davish-site \
 && chown -R tester:tester /etc/nginx

# Apache and Caddy for the Web server app (#278), on ports that leave 80
# and 443 to nginx: Apache on 8081, Caddy on 8082 and 8443 with automatic HTTPS
# off. Their stock sites go, so the tests see only test/sshd/webservers, and
# so does Apache's index.html, which nginx's default site would serve first.
# As for nginx, tester owns sites-enabled and may reload both (polkit).
RUN apt-get update \
 && apt-get install -y --no-install-recommends apache2 caddy \
 && rm -rf /var/lib/apt/lists/* \
 && sed -i 's/^Listen 80$/Listen 8081/; /Listen 443/d' /etc/apache2/ports.conf \
 && rm -f /etc/apache2/sites-enabled/* /etc/apache2/sites-available/* \
 && rm -f /var/www/html/index.html \
 && a2enmod -q proxy proxy_http
COPY webservers/apache2/ /etc/apache2/
COPY webservers/caddy/ /etc/caddy/
# OpenLiteSpeed: its config only, read by the app; no server runs.
COPY webservers/lsws/ /usr/local/lsws/
RUN ln -s ../sites-available/shop.conf /etc/apache2/sites-enabled/shop.conf \
 && chown -R tester:tester /etc/apache2/sites-enabled

# Docker runs inside this container, never the host's. tester is in the
# docker group, as on most servers that use Docker.
COPY --from=busybox / /opt/davish/busybox/
COPY containers.sh /opt/davish/containers.sh
RUN usermod -aG docker tester

# Podman too, rootless for tester, as many servers run it (ADR 0039). In a
# container inside a container it needs vfs storage and no cgroups; a real
# server needs neither.
RUN apt-get update \
 && apt-get install -y --no-install-recommends podman uidmap crun slirp4netns \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /home/tester/.config/containers \
 && printf '[storage]\ndriver = "vfs"\n' > /home/tester/.config/containers/storage.conf \
 && printf '[containers]\ncgroups = "disabled"\n[engine]\ncgroup_manager = "cgroupfs"\n' > /home/tester/.config/containers/containers.conf \
 && chown -R tester:tester /home/tester/.config

# Units for the Services tests: one that keeps running, one that always
# fails. tester may start, stop and restart davish-* units without sudo,
# and nothing else, so tests cover both success and "needs root".
COPY units/ /etc/systemd/system/
COPY polkit-tester.rules /etc/polkit-1/rules.d/50-davish-tester.rules
RUN systemctl enable davish-ok.service davish-crash.service davish-containers.service docker.service cron.service

# MongoDB on the host, as most servers run it: systemd, /etc/mongod.conf,
# authorization on, so Database tests cover the login (ADR 0017). The
# admin password is a throwaway for this container only.
RUN apt-get update \
 && apt-get install -y --no-install-recommends gnupg ca-certificates sqlite3 \
 && curl -fsSL https://www.mongodb.org/static/pgp/server-8.0.asc \
      | gpg --dearmor -o /usr/share/keyrings/mongodb-server-8.0.gpg \
 && echo "deb [ arch=amd64,arm64 signed-by=/usr/share/keyrings/mongodb-server-8.0.gpg ] https://repo.mongodb.org/apt/ubuntu noble/mongodb-org/8.0 multiverse" \
      > /etc/apt/sources.list.d/mongodb-org-8.0.list \
 && apt-get update \
 && apt-get install -y --no-install-recommends mongodb-org-server mongodb-mongosh mongodb-database-tools \
 && rm -rf /var/lib/apt/lists/*
COPY --from=mongo7 /usr/bin/mongod /usr/bin/mongod
RUN mongod --fork --dbpath /var/lib/mongodb --logpath /tmp/mongod-setup.log --bind_ip 127.0.0.1 \
 && mongosh --quiet --eval 'db.getSiblingDB("admin").createUser({user: "davish-admin", pwd: "davish-test-only", roles: ["root"]})' \
 && mongosh --quiet -u davish-admin -p davish-test-only --authenticationDatabase admin \
      --eval 'db.getSiblingDB("shop").orders.insertMany([{n: 1}, {n: 2}, {n: 3}])' \
 && mongod --shutdown --dbpath /var/lib/mongodb \
 && rm -f /tmp/mongod-setup.log \
 && chown -R mongodb:mongodb /var/lib/mongodb \
 && printf 'security:\n  authorization: enabled\n' >> /etc/mongod.conf \
 && systemctl enable mongod.service

# MariaDB and PostgreSQL on the host, for Database's table view (M71). shop
# holds tables with a strange name, NULL, binary and long text, and a view.
# tester reads MariaDB through its own unix_socket login (SELECT on shop
# only) and stays without sudo; PostgreSQL is read as root, by sudoer.
RUN apt-get update \
 && apt-get install -y --no-install-recommends mariadb-server mariadb-client postgresql postgresql-client \
 && rm -rf /var/lib/apt/lists/*
RUN (mysqld_safe --skip-networking >/tmp/mysqld.log 2>&1 &) \
 && for i in $(seq 1 60); do mysqladmin ping >/dev/null 2>&1 && break; sleep 1; done \
 && mysql -e "CREATE DATABASE shop; \
      CREATE TABLE shop.orders (id INT PRIMARY KEY, note TEXT, price DECIMAL(8,2), photo BLOB, made DATETIME); \
      INSERT INTO shop.orders VALUES (1, 'first', 9.50, NULL, '2026-12-01 10:00:00'), (2, NULL, 0.00, X'00FF10', NULL), (3, REPEAT('x', 400), 12.25, NULL, '2026-12-02 11:30:00'); \
      CREATE TABLE shop.\`we\`\`ird.name\` (\`a\"b\` VARCHAR(20)); INSERT INTO shop.\`we\`\`ird.name\` VALUES ('quoted'); \
      CREATE VIEW shop.cheap AS SELECT id, price FROM shop.orders WHERE price < 10; \
      CREATE USER 'tester'@'localhost' IDENTIFIED VIA unix_socket; \
      GRANT SELECT, SHOW VIEW ON shop.* TO 'tester'@'localhost';" \
 && mysqladmin shutdown \
 && rm -f /tmp/mysqld.log \
 && systemctl enable mariadb.service
RUN pgver=$(ls /usr/lib/postgresql | sort -V | tail -1) \
 && su postgres -c "/usr/lib/postgresql/$pgver/bin/pg_ctl -D /var/lib/postgresql/$pgver/main -o '-c config_file=/etc/postgresql/$pgver/main/postgresql.conf' -w start" \
 && su postgres -c "psql -v ON_ERROR_STOP=1 -c 'CREATE DATABASE shop;'" \
 && su postgres -c "psql -v ON_ERROR_STOP=1 -d shop -c \"CREATE TABLE orders (id int PRIMARY KEY, note text, price numeric(8,2), photo bytea, made timestamp); \
      INSERT INTO orders VALUES (1, 'first', 9.50, NULL, '2026-12-01 10:00'), (2, NULL, 0, '\\\\x00ff10', NULL); \
      CREATE SCHEMA app; CREATE TABLE app.\\\"Mixed Case\\\" (x int); INSERT INTO app.\\\"Mixed Case\\\" VALUES (7); \
      CREATE VIEW cheap AS SELECT id, price FROM orders WHERE price < 10;\"" \
 && su postgres -c "/usr/lib/postgresql/$pgver/bin/pg_ctl -D /var/lib/postgresql/$pgver/main -w stop"

# SQLite files for Database's Find: one tester can read, one only root
# can, and a .db file that is not SQLite at all.
RUN mkdir -p /srv/davish-app /var/lib/davish-private \
 && sqlite3 /srv/davish-app/app.db \
      "CREATE TABLE users(id INTEGER PRIMARY KEY, name TEXT); INSERT INTO users(name) VALUES ('a'), ('b');" \
 && sqlite3 /var/lib/davish-private/private.sqlite "CREATE TABLE t(x); INSERT INTO t VALUES (1);" \
 && echo 'not a database' > /srv/davish-app/notes.db \
 && chown -R tester:tester /srv/davish-app \
 && chmod 700 /var/lib/davish-private

# sudoer is an admin as most servers have one: in the sudo group, and sudo
# asks for a password (ADR 0018). tester stays without sudo. The password
# is a throwaway for this container only.
RUN useradd -m -s /bin/bash -G sudo,systemd-journal sudoer \
 && echo 'sudoer:davish-sudo-test-only' | chpasswd \
 && mkdir -p /home/sudoer/.ssh \
 && cp /home/tester/.ssh/authorized_keys /home/sudoer/.ssh/authorized_keys \
 && chown -R sudoer:sudoer /home/sudoer/.ssh \
 && chmod 700 /home/sudoer/.ssh \
 && chmod 600 /home/sudoer/.ssh/authorized_keys

# ufw for Security's rule delete (#325). It stays off: rules are added and
# deleted while inactive, so no test can cut the SSH port.
RUN apt-get update \
 && apt-get install -y --no-install-recommends ufw \
 && rm -rf /var/lib/apt/lists/*

EXPOSE 22
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
