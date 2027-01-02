# An SSH server that asks a password and then a one-time code through PAM,
# as servers with google-authenticator do (ADR 0059). Integration tests log
# in with both. The password and the code's seed are throwaway values for
# this container only. Never expose it outside localhost.
FROM ubuntu:24.04

RUN apt-get update \
 && apt-get install -y --no-install-recommends openssh-server libpam-google-authenticator \
 && rm -rf /var/lib/apt/lists/* \
 && mkdir -p /run/sshd \
 && rm -f /etc/ssh/ssh_host_* \
 && useradd -m -s /bin/bash otp \
 && echo 'otp:davish-test-only' | chpasswd \
 && printf 'DAVISHTESTONLYAAAAAAAAAAAA\n" TOTP_AUTH\n" WINDOW_SIZE 3\n' > /home/otp/.google_authenticator \
 && chown otp:otp /home/otp/.google_authenticator \
 && chmod 400 /home/otp/.google_authenticator \
 && sed -i '/^@include common-auth/a auth required pam_google_authenticator.so' /etc/pam.d/sshd

COPY keys/host_ed25519 /etc/ssh/ssh_host_ed25519_key
COPY otp/sshd_config /etc/ssh/sshd_config.d/otp.conf
RUN chmod 600 /etc/ssh/ssh_host_ed25519_key

EXPOSE 22
CMD ["/usr/sbin/sshd", "-D", "-e"]
