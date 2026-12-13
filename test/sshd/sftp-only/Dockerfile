# A tiny SSH server that allows only the SFTP subsystem. Integration tests
# use it to show that an SFTP-only connection never tries to run a command.
# Never expose it outside localhost.
FROM ubuntu:24.04

RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && useradd -m -s /usr/sbin/nologin sftp

COPY keys/host_ed25519 /etc/ssh/ssh_host_ed25519_key
COPY keys/client_ed25519.pub /home/sftp/.ssh/authorized_keys
COPY sftp-only/sshd_config /etc/ssh/sshd_config

RUN chmod 600 /etc/ssh/ssh_host_ed25519_key \
 && chown -R sftp:sftp /home/sftp \
 && chmod 700 /home/sftp/.ssh \
 && chmod 600 /home/sftp/.ssh/authorized_keys \
 && mkdir -p /home/sftp/keep \
 && printf 'stay\n' > /home/sftp/keep/stay.txt \
 && chown -R sftp:sftp /home/sftp/keep

EXPOSE 22
CMD ["/usr/sbin/sshd", "-D", "-e"]
