interface TransferRecipient {
  id: number;
  username: string;
}

interface TransferFile {
  name: string;
  path: string;
  size: number;
  isDir: boolean;
}

interface Transfer {
  id: number;
  from: string;
  message: string;
  files: TransferFile[];
  created: number; // unix time
  read: boolean;
}
