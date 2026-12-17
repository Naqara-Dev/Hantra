# A throwaway "VPS" for end-to-end tests: OpenSSH plus Docker in Docker.
FROM docker:29.1-dind
RUN apk upgrade --no-cache && apk add --no-cache openssh bash curl git shadow \
 && ssh-keygen -A \
 && echo 'root:e2e-root-password' | chpasswd \
 && adduser -D -s /bin/bash deploy && echo 'deploy:e2e-deploy-password' | chpasswd \
 && adduser -D -s /bin/bash git && echo 'git:e2e-git-password' | chpasswd \
 && printf 'PermitRootLogin yes\nPasswordAuthentication yes\nAllowTcpForwarding yes\nAllowAgentForwarding no\nX11Forwarding no\n' > /etc/ssh/sshd_config.d/e2e.conf \
 && grep -q '^Include /etc/ssh/sshd_config.d' /etc/ssh/sshd_config || sed -i '1i Include /etc/ssh/sshd_config.d/*.conf' /etc/ssh/sshd_config
COPY start.sh /start.sh
RUN chmod +x /start.sh
ENTRYPOINT ["/start.sh"]
