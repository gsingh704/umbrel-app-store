FROM archlinux:latest

ENV HOME=/home/coder \
    TERM=xterm-256color \
    LANG=C.UTF-8

RUN pacman -Syu --noconfirm && \
    pacman -S --noconfirm --needed \
      base-devel \
      git \
      curl \
      tmux \
      neovim \
      ripgrep \
      fd \
      jq \
      unzip \
      openssh \
      ttyd && \
    pacman -Scc --noconfirm && \
    groupadd -g 1000 coder && \
    useradd -m -u 1000 -g 1000 -s /bin/bash coder && \
    echo "coder ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/coder

USER 1000:1000
WORKDIR /home/coder

EXPOSE 7701

CMD ["ttyd", "-W", "-p", "7701", "-t", "titleFixed=Arch Dev", "-t", "fontSize=15", "/bin/bash"]
