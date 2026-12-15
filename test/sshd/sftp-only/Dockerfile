# A tiny SSH server that allows only the SFTP subsystem. Integration tests
# use it to show that an SFTP-only connection never tries to run a command.
# Never expose it outside localhost.
FROM ubuntu:24.04

RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && rm -f /etc/ssh/ssh_host_* \
 && useradd -m -s /bin/bash sftp \
 && mkdir -p /home/sftp/.ssh \
 && chmod 755 /home/sftp \
 && chmod 700 /home/sftp/.ssh \
 && chown -R sftp:sftp /home/sftp

# The distribution sshd_config stays: it is what the main test server logs
# in with. A full replacement was refusing the same key (UsePAM and the
# pubkey defaults never got set). The drop-in only narrows who may log in.
# ForceCommand is in the user's authorized_keys line, not a Match block:
# a Match in a file included at the top of sshd_config would swallow the
# rest of the distribution config.
COPY keys/host_ed25519 /etc/ssh/ssh_host_ed25519_key
COPY keys/client_ed25519.pub /home/sftp/.ssh/authorized_keys
COPY sftp-only/sshd_config /etc/ssh/sshd_config.d/sftp-only.conf

RUN chmod 600 /etc/ssh/ssh_host_ed25519_key \
 && sed -i '1s|^|restrict,command="/usr/lib/openssh/sftp-server" |' /home/sftp/.ssh/authorized_keys \
 && chown sftp:sftp /home/sftp/.ssh/authorized_keys \
 && chmod 600 /home/sftp/.ssh/authorized_keys \
 && mkdir -p /home/sftp/keep \
 && printf 'stay\n' > /home/sftp/keep/stay.txt \
 && chown -R sftp:sftp /home/sftp/keep

EXPOSE 22
CMD ["/usr/sbin/sshd", "-D", "-e"]
