package services

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type S3Uploader struct {
	Client        *s3.Client
	PresignClient *s3.PresignClient
	Bucket        string
	Region        string
}

func NewS3Uploader() (*S3Uploader, error) {
	sdkConfig, err := config.LoadDefaultConfig(context.TODO())
	if err != nil {
		return nil, fmt.Errorf("unable to load SDK config, %v", err)
	}

	// Create S3 client
	client := s3.NewFromConfig(sdkConfig)
	presignClient := s3.NewPresignClient(client)

	return &S3Uploader{
		Client:        client,
		PresignClient: presignClient,
		Bucket:        os.Getenv("AWS_BUCKET"),
		Region:        os.Getenv("AWS_REGION"),
	}, nil
}

// UploadFile uploads a file to S3 with Private Access
func (u *S3Uploader) UploadFile(filePath string, key string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("failed to open file found: %v", err)
	}
	defer file.Close()

	// Use Private ACL
	_, err = u.Client.PutObject(context.TODO(), &s3.PutObjectInput{
		Bucket: aws.String(u.Bucket),
		Key:    aws.String(key),
		Body:   file,
		ACL:    "private", 
	})

	if err != nil {
		return "", fmt.Errorf("failed to upload file to S3: %v", err)
	}

	// Return the Key (not the URL, since it's private)
	return key, nil
}

// GeneratePresignedURL generates a temporary URL for downloading the file
func (u *S3Uploader) GeneratePresignedURL(key string) (string, error) {
	presignedReq, err := u.PresignClient.PresignGetObject(context.TODO(), &s3.GetObjectInput{
		Bucket: aws.String(u.Bucket),
		Key:    aws.String(key),
	}, func(opts *s3.PresignOptions) {
		opts.Expires = 1 * time.Hour
	})

	if err != nil {
		return "", fmt.Errorf("failed to generate presigned URL: %v", err)
	}

	return presignedReq.URL, nil
}
