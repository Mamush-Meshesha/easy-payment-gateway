import { Kafka, KafkaConfig } from 'kafkajs';
import * as fs from 'fs';

let kafkaInstance: Kafka | null = null;

export interface KafkaTLSOptions {
  caPath: string;
  certPath: string;
  keyPath: string;
}

export const getKafkaClient = (clientId: string, brokers: string[], tlsOptions?: KafkaTLSOptions): Kafka => {
  if (!kafkaInstance) {
    const config: KafkaConfig = {
      clientId,
      brokers,
      retry: {
        initialRetryTime: 100,
        retries: 8,
      },
    };

    const saslUsername = process.env.KAFKA_SASL_USERNAME;
    const saslPassword = process.env.KAFKA_SASL_PASSWORD;

    if (saslUsername && saslPassword) {
      // The broker's certificate is always checked. Amazon MSK needs SCRAM-SHA-512.
      const mechanism = (process.env.KAFKA_SASL_MECHANISM || 'SCRAM-SHA-256').trim().toLowerCase();
      config.ssl = { rejectUnauthorized: true };
      if (mechanism === 'scram-sha-512') {
        config.sasl = { mechanism, username: saslUsername, password: saslPassword };
      } else if (mechanism === 'scram-sha-256') {
        config.sasl = { mechanism, username: saslUsername, password: saslPassword };
      } else {
        throw new Error(`KAFKA_SASL_MECHANISM "${mechanism}" is not supported (use SCRAM-SHA-256 or SCRAM-SHA-512)`);
      }
    } else if (tlsOptions) {
      config.ssl = {
        rejectUnauthorized: true,
        ca: [fs.readFileSync(tlsOptions.caPath, 'utf-8')],
        key: fs.readFileSync(tlsOptions.keyPath, 'utf-8'),
        cert: fs.readFileSync(tlsOptions.certPath, 'utf-8'),
      };
    }

    kafkaInstance = new Kafka(config);
  }
  return kafkaInstance;
};
